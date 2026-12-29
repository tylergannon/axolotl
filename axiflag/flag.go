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

// Reference describes the registered flags and the command's usage.
func (c *Command) Reference() axi.Reference {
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
			return axi.Write(out, c.Reference())
		}
		return c.Reference().Invalid(err.Error())
	}
	// flag stops at the first operand. Do not silently accept trailing
	// options as operands. An explicit -- permits literal dash-prefixed text.
	start := len(args) - c.NArg()
	if !c.hasSeparator(args[:start]) {
		for _, arg := range c.Args() {
			if arg == "--help" || arg == "-h" {
				return axi.Write(out, c.Reference())
			}
			if strings.HasPrefix(arg, "-") && arg != "-" {
				return c.Reference().Invalid("Unexpected " + arg + " after positional argument. Put flags first")
			}
		}
	}
	if c.NArg() != c.NArgs {
		return c.Reference().Invalid(fmt.Sprintf("Expected %d positional arguments, got %d", c.NArgs, c.NArg()))
	}
	seen := make(map[string]bool)
	c.Visit(func(f *flag.Flag) { seen[f.Name] = true })
	for _, name := range c.Required {
		if !seen[name] {
			return c.Reference().Invalid("--" + name + " is required")
		}
	}
	return c.Run(out, c.Args())
}

// Parse leaves no indication whether it consumed a final -- as a flag
// value or as the separator. Walk only the successfully parsed prefix.
func (c *Command) hasSeparator(prefix []string) bool {
	if len(prefix) == 0 || prefix[len(prefix)-1] != "--" {
		return false
	}
	for i := 0; i < len(prefix); i++ {
		arg := prefix[i]
		if arg == "--" {
			return true
		}
		name, _, inlineValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if inlineValue {
			continue
		}
		boolean, ok := c.Lookup(name).Value.(interface{ IsBoolFlag() bool })
		if !ok || !boolean.IsBoolFlag() {
			i++ // Skip the separate flag value, which may itself be --.
		}
	}
	return false
}
