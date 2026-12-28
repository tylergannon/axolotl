package axicobra

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	axi "github.com/tylergannon/axolotl"
)

func TestCommands(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, tc := range []struct {
		args string
		code int
		want string
	}{
		{"--version", 0, "1\n"},
		{"tasks list --help", 0, "--repo"},
		{"help tasks list", 0, "--limit"},
		{"help missing", 2, "tasks"},
		{"tasks list --lim", 2, "--limit"},
		{"tasks list extra", 2, "error:"},
		{"tasks list", 2, "required"},
		{"tasks missing", 2, "list"},
		{"missing", 2, "tasks"},
		{"tasks list --limit=5", 0, "count: 0"},
		{"tasks list --limit=0", 2, "Use a positive limit"},
		{"tasks list --limit=10", 1, "Command failed"},
		{"tasks list --limit=11", 1, "Cannot list"},
	} {
		t.Run(tc.args, func(t *testing.T) {
			var out bytes.Buffer
			handler := Commands(func() *cobra.Command {
				if tc.args == "--version" {
					t.Fatal("built root on version path")
				}
				root := &cobra.Command{Use: "tool"}
				root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
					if tc.args == "tasks list" {
						t.Fatal("pre-run before required flag validation")
					}
					return nil
				}
				root.PersistentFlags().String("repo", "", "Scope")
				group := &cobra.Command{Use: "tasks"}
				root.AddCommand(group)
				var limit int
				list := &cobra.Command{Use: "list", Short: "List tasks", RunE: func(cmd *cobra.Command, _ []string) error {
					switch limit {
					case 0:
						return axi.Usage("Invalid limit", "Use a positive limit")
					case 10:
						return errors.New("private details")
					case 11:
						return axi.Failure("Cannot list", "Retry later")
					}
					return axi.Write(cmd.OutOrStdout(), map[string]int{"count": 0})
				}}
				list.Flags().IntVar(&limit, "limit", 1, "Maximum rows")
				if err := list.MarkFlagRequired("limit"); err != nil {
					t.Fatal(err)
				}
				group.AddCommand(list, &cobra.Command{Use: "add", Run: func(*cobra.Command, []string) {}})
				return root
			})
			code := axi.Run(append([]string{"tool"}, strings.Fields(tc.args)...), "1", &out, handler)
			if code != tc.code || !strings.Contains(out.String(), tc.want) || strings.Contains(out.String(), "private details") {
				t.Fatalf("got %d %q", code, out.String())
			}
		})
	}
}
