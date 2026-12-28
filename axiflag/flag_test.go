package axiflag

import (
	"bytes"
	"io"
	"strings"
	"testing"

	axi "github.com/tylergannon/axolotl"
)

func TestFlags(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"--help"}, 0, "usage:"},
		{[]string{"--miss"}, 2, "--id"},
		{[]string{"--id"}, 2, "help:"},
		{[]string{"--id", "abc", "x"}, 2, "error:"},
		{[]string{"x"}, 2, "--id is required"},
		{[]string{"--id", "1", "x", "extra"}, 2, "help:"},
		{[]string{"x", "--oops"}, 2, "--oops"},
		{[]string{"x", "--help"}, 0, "usage:"},
		{[]string{"--id=1", "--", "--item"}, 0, `item: "--item"`},
	} {
		cmd := New("tool show --id <n> <item>", "Show item")
		cmd.Int("id", 0, "Item ID")
		cmd.Required = []string{"id"}
		cmd.NArgs = 1
		cmd.Run = func(out io.Writer, args []string) error {
			if tc.code != 0 || tc.want == "usage:" {
				t.Fatalf("handler ran for %v", tc.args)
			}
			return axi.Write(out, map[string]string{"item": args[0]})
		}
		var out bytes.Buffer
		code := axi.Run(append([]string{"tool"}, tc.args...), "1", &out, cmd.Execute)
		if code != tc.code || !strings.Contains(out.String(), tc.want) {
			t.Errorf("%v => %d %q", tc.args, code, out.String())
		}
	}
}
