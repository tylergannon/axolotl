package axolotl

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, tc := range []struct {
		name   string
		err    error
		status int
		want   string
	}{
		{"success", nil, 0, ""},
		{"usage", Usage("Missing ID", "here view <id>"), 2, "error: Missing ID\nhelp: here view <id>\n"},
		{"failure", Failure("Cannot save", "Check permissions"), 1, "error: Cannot save\nhelp: Check permissions\n"},
		{"dependency", errors.New("internal details"), 1, "error: Command failed\nhelp: Check the input and retry\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			status := Run([]string{"here", "view", "-v"}, "1", &out, func(_ io.Writer, args []string) error {
				if len(args) != 2 || args[1] != "-v" {
					t.Fatalf("args = %q", args)
				}
				return tc.err
			})
			if status != tc.status || out.String() != tc.want {
				t.Fatalf("got %d %q", status, out.String())
			}
		})
	}
}

func TestVersionEvenWithoutState(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", "")
	for _, flag := range []string{"-v", "-V", "--version"} {
		var out bytes.Buffer
		if Run([]string{"here", flag}, "1.2.3", &out, nil) != 0 || out.String() != "1.2.3\n" {
			t.Fatal(flag, out.String())
		}
	}
}

func TestLogFallbackAndPrivateFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AXOLOTL_LOG", "1")
	t.Setenv("AXOLOTL_SESSION", "")
	t.Setenv("AXOLOTL_CALLER", "manual")
	t.Setenv("XDG_STATE_HOME", "relative")
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".local", "state", "axolotl")
	path := filepath.Join(dir, "invocations.log")
	if err := Record([]string{"here", "a\nb"}); err != nil {
		t.Fatal(err)
	}
	for p, mode := range map[string]os.FileMode{dir: 0700, path: 0600} {
		info, err := os.Stat(p)
		if err != nil || info.Mode().Perm() != mode {
			t.Fatalf("stat %s: %v, %v", p, info, err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil || bytes.Count(data, []byte("\n")) != 1 || !strings.HasSuffix(string(data), " manual explicit - - attempt - - \"here\" \"a\\nb\"\n") {
		t.Fatalf("%s: %v", data, err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if err := Record([]string{"here"}); err == nil {
		t.Fatal("accepted non-private file")
	}
}

func TestTable(t *testing.T) {
	var out bytes.Buffer
	type Task struct {
		ID    int    `json:"id"`
		Title string `json:"title"`
	}
	err := Write(&out, struct {
		Tasks []Task `json:"tasks"`
	}{[]Task{{1, "a,b"}, {2, "c"}}})
	if err != nil || out.String() != "tasks[2]{id,title}:\n  1,\"a,b\"\n  2,c\n" {
		t.Fatalf("%q, %v", out.String(), err)
	}
}

func TestPreview(t *testing.T) {
	const text = "a界🦎z"
	for _, limit := range []int{0, 4, 100} {
		if body, hint := Preview(text, limit, "unused"); body != text || hint != "" {
			t.Fatalf("unexpected truncation: %q %q", body, hint)
		}
	}
	body, hint := Preview(text, 3, "show --full")
	if body != "a界🦎…" || hint != "Truncated, 4 characters total. Run show --full" {
		t.Fatalf("%q %q", body, hint)
	}
}
