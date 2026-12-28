// Package axiflag adapts the standard library's flag.FlagSet to Axolotl.
package axiflag

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	axi "github.com/tylergannon/axolotl"
)

// Command is a single-use flag set for a leaf command. NArgs is exact.
// Register flags before Execute. Standard flag parsing stops at the first operand.
type Command struct {
	*flag.FlagSet
	UsageLine, Description string
	Examples, Required     []string
	NArgs                  int
	Run                    axi.Handler
}

// New makes a quiet FlagSet that returns errors to the caller.
func New(usage, description string) *Command {
	fs := flag.NewFlagSet(usage, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	return &Command{FlagSet: fs, UsageLine: usage, Description: description}
}

func (c *Command) reference() axi.Reference {
	ref := axi.Reference{Usage: c.UsageLine, Description: c.Description, Examples: c.Examples,
		Flags: []string{"-h, --help  Show command help"}}
	c.VisitAll(func(f *flag.Flag) {
		ref.Flags = append(ref.Flags, fmt.Sprintf("--%s  %s (default %q)", f.Name, f.Usage, f.DefValue))
	})
	if len(c.Required) != 0 {
		ref.Flags = append(ref.Flags, "Required: --"+strings.Join(c.Required, ", --"))
	}
	return ref
}

// Execute validates the command before invoking its handler.
func (c *Command) Execute(out io.Writer, args []string) error {
	if err := c.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return axi.Write(out, c.reference())
		}
		return c.reference().Invalid(err.Error())
	}
	// flag stops at the first operand. Do not silently accept trailing
	// options as operands. An explicit -- permits literal dash-prefixed text.
	start := len(args) - c.NArg()
	if start == 0 || args[start-1] != "--" {
		for _, arg := range c.Args() {
			if arg == "--help" || arg == "-h" {
				return axi.Write(out, c.reference())
			}
			if strings.HasPrefix(arg, "-") && arg != "-" {
				return c.reference().Invalid("Unexpected " + arg + " after positional argument. Put flags first")
			}
		}
	}
	if c.NArg() != c.NArgs {
		return c.reference().Invalid(fmt.Sprintf("Expected %d positional arguments, got %d", c.NArgs, c.NArg()))
	}
	seen := make(map[string]bool)
	c.Visit(func(f *flag.Flag) { seen[f.Name] = true })
	for _, name := range c.Required {
		if !seen[name] {
			return c.reference().Invalid("--" + name + " is required")
		}
	}
	return c.Run(out, c.Args())
}
