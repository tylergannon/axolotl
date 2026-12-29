package axolotl

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Record appends the complete, unredacted argv, including argv[0], unless
// AXOLOTL_LOG=0. AXOLOTL_SESSION can attach an opaque correlation label.
// Direct records have no runner outcome. Call only when bypassing Run.
func Record(argv []string) error {
	_, err := record(argv, false)
	return err
}

type invocation struct {
	file    *os.File
	id      string
	started time.Time
}

func record(argv []string, trackOutcome bool) (*invocation, error) {
	if os.Getenv("AXOLOTL_LOG") == "0" {
		return nil, nil
	}
	started := time.Now()
	f, err := openLedger()
	if err != nil {
		return nil, err
	}
	var id string
	// Do not keep a closed standard descriptor occupied across dispatch.
	if trackOutcome && f.Fd() >= 3 {
		id = invocationID()
	}
	line := encode(started.UnixMilli(), argv, sessionLabel(os.Getenv("AXOLOTL_SESSION")), id, detectCaller(os.LookupEnv))
	err = appendLine(f, line)
	if err != nil || id == "" {
		f.Close()
		return nil, err
	}
	return &invocation{f, id, started}, nil
}

func invocationID() string {
	// The ledger already targets Unix. A file read lets us fall back to a
	// plain attempt if system entropy is unavailable.
	random, err := os.Open("/dev/urandom")
	if err != nil {
		return ""
	}
	defer random.Close()
	var bytes [16]byte
	if _, err := io.ReadFull(random, bytes[:]); err != nil {
		return ""
	}
	return hex.EncodeToString(bytes[:])
}

func (a *invocation) complete(status int) {
	line := fmt.Appendf(nil, "- - - - %s result %d %d", a.id, status, time.Since(a.started).Milliseconds())
	_ = appendLine(a.file, line)
}

func openLedger() (*os.File, error) {
	state := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		home := os.Getenv("HOME")
		if !filepath.IsAbs(home) {
			return nil, errors.New("no absolute state directory")
		}
		state = filepath.Join(home, ".local", "state")
	}
	dir := filepath.Join(state, "axolotl")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("invalid log directory")
	}
	return os.OpenFile(filepath.Join(dir, "invocations.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
}

func appendLine(f *os.File, line []byte) (err error) {
	if err := lockLedger(f); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlockLedger(f)) }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return errors.New("log must be a private regular file")
	}
	_, err = f.Write(append(line, '\n'))
	return err
}

// os.File has no advisory lock method. Use the standard library's Flock
// wrapper, as cmd/go does. Zig's std.Io holds the same lock across its
// length lookup and positional write.
func lockLedger(f *os.File) error {
	deadline := time.Now().Add(50 * time.Millisecond)
	fd := int(f.Fd())
	for {
		err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
		if err != syscall.EWOULDBLOCK && err != syscall.EINTR {
			return err
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return err
		}
		time.Sleep(min(2*time.Millisecond, remaining))
	}
}

func unlockLedger(f *os.File) error {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		if err != syscall.EINTR {
			return err
		}
	}
}

func sessionLabel(value string) string {
	if len(value) > 64 {
		return ""
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if !('A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' ||
			c == '.' || c == '_' || c == '-') {
			return ""
		}
	}
	return value
}

type callerContext struct {
	Caller string
	Source string
}

func detectCaller(lookup func(string) (string, bool)) callerContext {
	if value, present := lookup("AXOLOTL_CALLER"); present {
		switch value {
		case "openai":
			value = "codex"
		case "agy":
			value = "antigravity"
		case "shell":
			value = "manual"
		}
		switch value {
		case "claude", "codex", "antigravity", "manual", "unknown":
			return callerContext{value, "explicit"}
		default:
			return callerContext{"unknown", "unknown"}
		}
	}
	claude, _ := lookup("CLAUDECODE")
	codex, _ := lookup("CODEX_THREAD_ID")
	antigravity, _ := lookup("ANTIGRAVITY_AGENT")
	switch {
	case claude == "1" && codex == "" && antigravity != "1":
		return callerContext{"claude", "inferred"}
	case claude != "1" && codex != "" && antigravity != "1":
		return callerContext{"codex", "inferred"}
	case claude != "1" && codex == "" && antigravity == "1":
		return callerContext{"antigravity", "inferred"}
	default:
		return callerContext{"unknown", "unknown"}
	}
}

func encode(ms int64, argv []string, session, id string, caller callerContext) []byte {
	if session == "" {
		session = "-"
	} else {
		// Session labels only contain safe ASCII. Quoting distinguishes a
		// literal "-" label from the placeholder for an absent label.
		session = "\"" + session + "\""
	}
	if id == "" {
		id = "-"
	}
	line := fmt.Appendf(nil, "%d %s %s %s %s attempt - -", ms, caller.Caller, caller.Source, session, id)
	for _, arg := range argv {
		line = appendArg(line, arg)
	}
	return line
}

// Escape bytes rather than runes so any OS argument can be recovered exactly.
func appendArg(line []byte, arg string) []byte {
	const digits = "0123456789abcdef"
	line = append(line, ' ', '"')
	for i := 0; i < len(arg); i++ {
		c := arg[i]
		switch c {
		case '"', '\\':
			line = append(line, '\\', c)
		case '\t':
			line = append(line, '\\', 't')
		case '\n':
			line = append(line, '\\', 'n')
		case '\r':
			line = append(line, '\\', 'r')
		default:
			if c < 0x20 || c > 0x7e {
				line = append(line, '\\', 'x', digits[c>>4], digits[c&0xf])
			} else {
				line = append(line, c)
			}
		}
	}
	return append(line, '"')
}
