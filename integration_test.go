//go:build integration

package axolotl_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/toon-format/toon-go"
)

// Exercise real OS argument vectors and mixed-language file locking.
func TestInterop(t *testing.T) {
	tmp := t.TempDir()
	bins := []string{filepath.Join(tmp, "bin", "here"), filepath.Join(tmp, "flag"), filepath.Join(tmp, "cobra")}
	for _, args := range [][]string{
		{"zig", "build", "example", "--prefix", tmp},
		{"go", "build", "-o", bins[1], "./examples/flag"},
		{"go", "build", "-o", bins[2], "./examples/cobra"},
	} {
		if data, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s: %v", args, data, err)
		}
	}
	state := filepath.Join(tmp, "state")
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("HOME", tmp)
	t.Setenv("AXOLOTL_LOG", "1")
	t.Setenv("AXOLOTL_SESSION", "integration.synthetic")
	path := filepath.Join(state, "axolotl", "invocations.log")
	legacy := map[string]string{
		filepath.Join(state, "axolotl", "invocations.jsonl"): "{\"ts_ms\":1,\"argv\":[\"old\"]}\n",
		filepath.Join(state, "axolotl", "invocations.tsv"):   "1\told\tattempt\n",
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	for file, contents := range legacy {
		if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	readonly, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer readonly.Close()
	type expectedInvocation struct {
		args   []string
		status int
	}
	var expected []expectedInvocation
	for _, bin := range bins {
		var bare []byte
		for _, tc := range []struct {
			args   []string
			status int
			field  string
		}{
			{nil, 0, "bin"},
			{[]string{"-v"}, 0, "version"},
			{[]string{"-V"}, 0, "version"},
			{[]string{"--version"}, 0, "version"},
			{[]string{"--help"}, 0, "manual"},
			{[]string{"--manual"}, 0, "usage"},
			{[]string{"--format", "toon"}, 0, "bin"},
			{[]string{"--format", "json"}, 0, "json"},
			{[]string{"--format", "invalid"}, 2, "error"},
			{[]string{"--base"}, 0, "directory"},
			{[]string{"--oops"}, 2, "error"},
			{[]string{"", "a b", "x\ny\tz", "δ,|\\\""}, 2, "error"},
			{[]string{"--", "\xff", ""}, 2, "error"},
		} {
			cmd := exec.Command(bin, tc.args...)
			if len(tc.args) > 0 {
				switch tc.args[0] {
				case "":
					cmd.Args[0] = "tool\tname\n"
				case "--":
					cmd.Args[0] = "tool\xff"
				}
			}
			expected = append(expected, expectedInvocation{cmd.Args, tc.status})
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if err != nil && !errors.As(err, new(*exec.ExitError)) {
				t.Fatal(err)
			}
			if cmd.ProcessState.ExitCode() != tc.status || stderr.Len() > 0 {
				t.Fatalf("%q: %v, stdout %q stderr %q", cmd.Args, err, out, stderr.String())
			}
			if tc.field == "version" {
				if string(out) != "1.0.0\n" {
					t.Fatalf("version: %q", out)
				}
				continue
			}
			if tc.field == "json" {
				var doc struct {
					Directory string `json:"directory"`
					Basename  string `json:"basename"`
				}
				if err := json.Unmarshal(out, &doc); err != nil || !filepath.IsAbs(doc.Directory) || doc.Basename != filepath.Base(doc.Directory) {
					t.Fatalf("%q: invalid JSON view: %v %s", cmd.Args, err, out)
				}
				continue
			}
			var doc map[string]any
			if err := toon.Unmarshal(out, &doc); err != nil || doc[tc.field] == nil {
				t.Fatalf("%q: %v %s", cmd.Args, err, out)
			}
			if tc.field == "bin" && (!strings.HasPrefix(doc["bin"].(string), "~/") || doc["description"] == nil || doc["directory"] == nil || doc["basename"] == nil) {
				t.Fatalf("incomplete home: %s", out)
			}
			if len(tc.args) == 0 {
				bare = out
			}
			if tc.field == "manual" && (!bytes.HasPrefix(out, bare) || !strings.HasSuffix(fmt.Sprint(doc["manual"]), " --manual")) {
				t.Fatalf("help does not extend the home view: %s", out)
			}
			hint := "--base"
			if len(tc.args) > 0 && tc.args[0] == "--format" {
				hint = "--format json"
			}
			if tc.status == 2 && !strings.Contains(fmt.Sprint(doc["help"]), hint) {
				t.Fatalf("missing hint: %s", out)
			}
		}
		cmd := exec.Command(bin, "--version")
		cmd.Stdout = readonly
		expected = append(expected, expectedInvocation{cmd.Args, 1})
		if err := cmd.Run(); err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
			t.Fatalf("%s: expected stdout write failure: %v", bin, err)
		}
	}
	rows := readLog(t, path)
	if len(rows) != len(expected) {
		t.Fatalf("got %d records for %d calls", len(rows), len(expected))
	}
	for i, want := range expected {
		row := rows[i]
		if !slices.Equal(row.args, want.args) || row.status != want.status || row.session != "integration.synthetic" {
			t.Fatalf("got %#v, want %#v for integration.synthetic", row, want)
		}
	}
	for file, contents := range legacy {
		if data, err := os.ReadFile(file); err != nil || string(data) != contents {
			t.Fatalf("legacy ledger %s changed: %q, %v", file, data, err)
		}
	}
	t.Run("held ledger", func(t *testing.T) {
		testContendedLedger(t, bins)
	})
	// Concurrent first use, with lines longer than a typical write buffer.
	if err := os.RemoveAll(state); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	const calls = 36
	batch := make(map[string]int)
	for i := 0; i < calls; i++ {
		bin := bins[i%3]
		session := fmt.Sprintf("batch-%d", i%2)
		args, status := []string{fmt.Sprint(i), strings.Repeat("a\nb", 4096)}, 2
		if i%4 == 0 {
			args, status = []string{"--version"}, 0
		}
		cmd := exec.Command(bin, args...)
		cmd.Env = append(cmd.Environ(), "AXOLOTL_SESSION="+session)
		batch[receiptKey(cmd.Args, status, session)]++
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := cmd.Run()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != status {
				t.Errorf("child %d: %v", i, err)
			}
		}()
	}
	wg.Wait()
	for _, row := range readLog(t, path) {
		key := receiptKey(row.args, row.status, row.session)
		if batch[key] == 0 {
			t.Fatalf("unexpected or repeated record for %q in %s", row.args[0], row.session)
		}
		batch[key]--
	}
	for key, remaining := range batch {
		if remaining != 0 {
			t.Fatalf("missing records for %.100q", key)
		}
	}
	t.Setenv("AXOLOTL_LOG", "0")
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "disabled"))
	for _, bin := range bins {
		if out, err := exec.Command(bin, "--version").CombinedOutput(); err != nil || string(out) != "1.0.0\n" {
			t.Fatalf("%s: %v %q", bin, err, out)
		}
	}
	if _, err := os.Stat(os.Getenv("XDG_STATE_HOME")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("disabled logging touched state: %v", err)
	}
	t.Setenv("AXOLOTL_LOG", "1")
	t.Setenv("AXOLOTL_SESSION", "invalid label")
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "unlabeled"))
	for _, bin := range bins {
		if err := exec.Command(bin, "--version").Run(); err != nil {
			t.Fatal(err)
		}
	}
	rows = readLog(t, filepath.Join(os.Getenv("XDG_STATE_HOME"), "axolotl", "invocations.log"))
	if len(rows) != len(bins) {
		t.Fatalf("got %d unlabeled rows", len(rows))
	}
	for _, row := range rows {
		if row.session != "" || row.status != 0 {
			t.Fatalf("expected unlabeled success: %#v", row)
		}
	}
	t.Setenv("AXOLOTL_SESSION", "")
	callerState := filepath.Join(tmp, "callers")
	t.Setenv("XDG_STATE_HOME", callerState)
	for _, bin := range bins {
		for _, tc := range []struct {
			env            []string
			caller, source string
		}{
			{nil, "unknown", "unknown"},
			{[]string{"CLAUDECODE=1"}, "claude", "inferred"},
			{[]string{"CODEX_THREAD_ID=synthetic"}, "codex", "inferred"},
			{[]string{"ANTIGRAVITY_AGENT=1"}, "antigravity", "inferred"},
			{[]string{"CLAUDECODE=1", "ANTIGRAVITY_AGENT=1"}, "unknown", "unknown"},
			{[]string{"CLAUDECODE=1", "AXOLOTL_CALLER=openai"}, "codex", "explicit"},
			{[]string{"CODEX_THREAD_ID=synthetic", "AXOLOTL_CALLER=manual"}, "manual", "explicit"},
			{[]string{"CLAUDECODE=1", "AXOLOTL_CALLER=invalid"}, "unknown", "unknown"},
			{[]string{"CLAUDECODE=1", "AXOLOTL_CALLER="}, "unknown", "unknown"},
		} {
			cmd := exec.Command(bin, "--", "\xff")
			for _, entry := range cmd.Environ() {
				name, _, _ := strings.Cut(entry, "=")
				switch name {
				case "AXOLOTL_CALLER", "CLAUDECODE", "CODEX_THREAD_ID", "ANTIGRAVITY_AGENT":
					continue
				}
				cmd.Env = append(cmd.Env, entry)
			}
			cmd.Env = append(cmd.Env, tc.env...)
			if err := cmd.Run(); err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 2 {
				t.Fatalf("%s: expected usage error: %v", bin, err)
			}
			logged := readLog(t, filepath.Join(callerState, "axolotl", "invocations.log"))
			row := logged[len(logged)-1]
			if row.caller != tc.caller || row.source != tc.source || row.status != 2 {
				t.Fatalf("%s %q: unexpected attribution: %#v", bin, tc.env, row)
			}
		}
	}
	t.Setenv("XDG_STATE_HOME", state)
	// A log path occupied by a directory must not interfere with the command.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	for _, bin := range bins {
		if out, err := exec.Command(bin, "--version").CombinedOutput(); err != nil || string(out) != "1.0.0\n" {
			t.Fatalf("%s: %v %q", bin, err, out)
		}
	}
}

func testContendedLedger(t *testing.T, bins []string) {
	t.Helper()
	state := t.TempDir()
	path := filepath.Join(state, "axolotl", "invocations.log")
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	guard, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer guard.Close()
	if err := syscall.Flock(int(guard.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	for _, bin := range bins {
		var optedOut []byte
		for _, log := range []string{"0", "1"} {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			cmd := exec.CommandContext(ctx, bin, "--help")
			cmd.Env = append(cmd.Environ(), "XDG_STATE_HOME="+state, "AXOLOTL_LOG="+log)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			cancel()
			if err != nil || len(out) == 0 || stderr.Len() != 0 {
				t.Fatalf("%s AXOLOTL_LOG=%s with lock held: %v, stdout %q, stderr %q", bin, log, err, out, stderr.String())
			}
			if log == "0" {
				optedOut = out
			} else if !bytes.Equal(optedOut, out) {
				t.Fatalf("%s help output changed with logging enabled and lock held", bin)
			}
		}
	}
	if data, err := os.ReadFile(path); err != nil || len(data) != 0 {
		t.Fatalf("held ledger changed: %q, %v", data, err)
	}
}

type loggedInvocation struct {
	args    []string
	session string
	caller  string
	source  string
	status  int
}

func receiptKey(args []string, status int, session string) string {
	return fmt.Sprintf("%d\x00%s\x00%s", status, session, strings.Join(args, "\x00"))
}

func readLog(t *testing.T, path string) []loggedInvocation {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(data, []byte("\n")) {
		t.Fatal("missing final newline")
	}
	var rows []loggedInvocation
	pending := make(map[string]int)
	ids := make(map[string]bool)
	for i, line := range bytes.Split(data[:len(data)-1], []byte("\n")) {
		cells := strings.SplitN(string(line), " ", 9)
		if len(cells) < 8 {
			t.Fatalf("line %d has %d fields", i+1, len(cells))
		}
		ts, caller, source, session, id := cells[0], cells[1], cells[2], cells[3], cells[4]
		event, exit, duration := cells[5], cells[6], cells[7]
		if len(id) != 32 || strings.Trim(id, "0123456789abcdef") != "" {
			t.Fatalf("invalid invocation ID at line %d: %q", i+1, id)
		}
		if event == "result" {
			index, ok := pending[id]
			status, statusErr := strconv.Atoi(exit)
			elapsed, durationErr := strconv.ParseInt(duration, 10, 64)
			if !ok || ts != "-" || caller != "-" || source != "-" || session != "-" ||
				len(cells) != 8 || statusErr != nil || (duration != "-" && (durationErr != nil || elapsed < 0)) {
				t.Fatalf("invalid result at line %d: %s", i+1, line)
			}
			rows[index].status = status
			delete(pending, id)
			continue
		}
		ms, err := strconv.ParseInt(ts, 10, 64)
		if event != "attempt" || ids[id] || err != nil || ms <= 0 || exit != "-" || duration != "-" {
			t.Fatalf("invalid attempt at line %d: %s", i+1, line)
		}
		if session == "-" {
			session = ""
		} else {
			session, err = strconv.Unquote(session)
			if err != nil || session == "" {
				t.Fatalf("invalid session at line %d: %s", i+1, line)
			}
		}
		var args []string
		if len(cells) == 9 {
			remaining := cells[8]
			for {
				quoted, err := strconv.QuotedPrefix(remaining)
				if err != nil || quoted[0] != '"' {
					t.Fatalf("invalid argv at line %d: %q", i+1, remaining)
				}
				arg, err := strconv.Unquote(quoted)
				if err != nil {
					t.Fatalf("invalid argument at line %d: %v", i+1, err)
				}
				args = append(args, arg)
				if len(quoted) == len(remaining) {
					break
				}
				remaining = remaining[len(quoted):]
				var ok bool
				remaining, ok = strings.CutPrefix(remaining, " ")
				if !ok {
					t.Fatalf("missing argument separator at line %d", i+1)
				}
			}
		}
		ids[id] = true
		pending[id] = len(rows)
		rows = append(rows, loggedInvocation{args: args, session: session, caller: caller, source: source})
	}
	if len(pending) != 0 {
		t.Fatalf("%d attempts have no result", len(pending))
	}
	return rows
}
