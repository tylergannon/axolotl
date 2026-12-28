package axolotl

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unicode/utf8"
)

// Record appends the complete, unredacted argv, including argv[0]. Use it
// directly only for a custom entry point. Run already calls it once.
func Record(argv []string) error {
	state := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		home := os.Getenv("HOME")
		if !filepath.IsAbs(home) {
			return errors.New("no absolute state directory")
		}
		state = filepath.Join(home, ".local", "state")
	}
	line, err := encode(time.Now().UnixMilli(), argv)
	if err != nil {
		return err
	}
	dir := filepath.Join(state, "axolotl")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("invalid log directory")
	}
	f, err := os.OpenFile(filepath.Join(dir, "invocations.jsonl"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return errors.New("log must be a private regular file")
	}
	if err := lock(f); err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	return err
}

// os.File has no advisory lock method. Use the standard library's Flock
// wrapper, as cmd/go does. Closing f releases the lock. Zig's std.Io holds
// the same lock across its length lookup and positional write.
func lock(f *os.File) error {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if err != syscall.EINTR {
			return err
		}
	}
}

func encode(ms int64, argv []string) ([]byte, error) {
	for _, arg := range argv {
		if utf8.ValidString(arg) {
			continue
		}
		// encoding/json replaces invalid UTF-8 in strings. Marshal byte slices
		// instead to preserve the exact argument vector in this rare case.
		raw := make([][]byte, len(argv))
		for i, s := range argv {
			raw[i] = []byte(s)
		}
		return json.Marshal(struct {
			Time int64    `json:"ts_ms"`
			Args [][]byte `json:"argv_base64"`
		}{ms, raw})
	}
	if argv == nil {
		argv = []string{}
	}
	return json.Marshal(struct {
		Time int64    `json:"ts_ms"`
		Args []string `json:"argv"`
	}{ms, argv})
}
