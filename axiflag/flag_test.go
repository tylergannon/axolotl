package axiflag

import (
	"bytes"
	"io"
	"strconv"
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

func TestSeparatorAfterFlagValues(t *testing.T) {
	for _, tc := range []struct {
		name, wantErr, wantOutput string
		args                      []string
		run                       bool
	}{
		{name: "value", args: []string{"--label", "--", "sample", "--bogus"}, wantErr: "Unexpected --bogus"},
		{name: "value then help", args: []string{"--label", "--", "sample", "--help"}, wantOutput: "usage:"},
		{name: "value then separator", args: []string{"--label", "--", "--", "sample", "--bogus"}, run: true},
		{name: "inline value then separator", args: []string{"-label=--", "--", "sample", "--bogus"}, run: true},
		{name: "custom bool then separator", args: []string{"--active", "--", "sample", "--help"}, run: true},
		{name: "dash operand", args: []string{"--label", "--", "sample", "-"}, run: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := New("tool show [--label TEXT] ITEM ITEM", "Show items")
			cmd.String("label", "", "Label")
			var active boolOption
			cmd.Var(&active, "active", "Include active items")
			cmd.NArgs = 2
			ran := false
			cmd.Run = func(_ io.Writer, args []string) error {
				ran = true
				if args[1] != tc.args[len(tc.args)-1] {
					t.Fatalf("unexpected operands %q", args)
				}
				return nil
			}
			var out bytes.Buffer
			err := cmd.Execute(&out, tc.args)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error %v, want %q", err, tc.wantErr)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if ran != tc.run || !strings.Contains(out.String(), tc.wantOutput) {
				t.Fatalf("ran %t, output %q, error %v", ran, out.String(), err)
			}
		})
	}
}

type boolOption bool

func (b *boolOption) String() string   { return strconv.FormatBool(bool(*b)) }
func (b *boolOption) IsBoolFlag() bool { return true }
func (b *boolOption) Set(s string) error {
	value, err := strconv.ParseBool(s)
	*b = boolOption(value)
	return err
}
