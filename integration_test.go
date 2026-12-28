//go:build integration

package axolotl_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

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
	path := filepath.Join(state, "axolotl", "invocations.jsonl")
	var expected [][]string
	for _, bin := range bins {
		for _, tc := range []struct {
			args   []string
			status int
			field  string
		}{
			{nil, 0, "bin"},
			{[]string{"-v"}, 0, "version"},
			{[]string{"-V"}, 0, "version"},
			{[]string{"--version"}, 0, "version"},
			{[]string{"--help"}, 0, "usage"},
			{[]string{"--base"}, 0, "directory"},
			{[]string{"--oops"}, 2, "error"},
			{[]string{"", "a b", "x\ny\tz", "δ,|\\\""}, 2, "error"},
			{[]string{"--", "\xff", ""}, 2, "error"},
		} {
			cmd := exec.Command(bin, tc.args...)
			expected = append(expected, cmd.Args)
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
			var doc map[string]any
			if err := toon.Unmarshal(out, &doc); err != nil || doc[tc.field] == nil {
				t.Fatalf("%q: %v %s", cmd.Args, err, out)
			}
			if tc.field == "bin" && (!strings.HasPrefix(doc["bin"].(string), "~/") || doc["description"] == nil || doc["directory"] == nil) {
				t.Fatalf("incomplete home: %s", out)
			}
			if tc.status == 2 && !strings.Contains(fmt.Sprint(doc["help"]), "--base") {
				t.Fatalf("missing hint: %s", out)
			}
		}
	}
	rows := readLog(t, path)
	if len(rows) != len(expected) {
		t.Fatalf("got %d records for %d calls", len(rows), len(expected))
	}
	for i, args := range expected {
		if !slices.Equal(rows[i], args) {
			t.Fatalf("got %q, want %q", rows[i], args)
		}
	}
	// Concurrent first use, with lines longer than a typical write buffer.
	if err := os.RemoveAll(state); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	const calls = 36
	for i := 0; i < calls; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmd := exec.Command(bins[i%3], fmt.Sprint(i), strings.Repeat("a\nb", 4096))
			if err := cmd.Run(); err == nil || cmd.ProcessState.ExitCode() != 2 {
				t.Errorf("child %d: %v", i, err)
			}
		}()
	}
	wg.Wait()
	seen := make(map[string]bool)
	for _, args := range readLog(t, path) {
		if len(args) != 3 || len(args[2]) != 12288 || seen[args[1]] {
			t.Fatalf("broken or repeated record")
		}
		seen[args[1]] = true
	}
	if len(seen) != calls {
		t.Fatalf("only %d/%d distinct records", len(seen), calls)
	}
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

func readLog(t *testing.T, path string) [][]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(data, []byte("\n")) {
		t.Fatal("missing final newline")
	}
	var rows [][]string
	for i, line := range bytes.Split(data[:len(data)-1], []byte("\n")) {
		var record struct {
			Time int64    `json:"ts_ms"`
			Args []string `json:"argv"`
			Raw  [][]byte `json:"argv_base64"`
		}
		if err := json.Unmarshal(line, &record); err != nil || record.Time <= 0 || (record.Args == nil) == (record.Raw == nil) {
			t.Fatalf("invalid line %d: %v", i, err)
		}
		for _, arg := range record.Raw {
			record.Args = append(record.Args, string(arg))
		}
		rows = append(rows, record.Args)
	}
	return rows
}
