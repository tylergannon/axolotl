// Package axicobra adapts a Cobra command tree to Axolotl.
package axicobra

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	axi "github.com/tylergannon/axolotl"
)

// Commands builds a fresh root only after Run has handled version probes.
// Commands without an Args validator accept no positional arguments.
func Commands(build func() *cobra.Command) axi.Handler {
	return CommandsWithHelp(build, nil)
}

// CommandsWithHelp lets the application render help for the resolved command.
// A nil renderer uses the default TOON reference. Parse errors retain their
// structured reference, even when the application renders help differently.
func CommandsWithHelp(build func() *cobra.Command, help func(*cobra.Command) error) axi.Handler {
	return func(out io.Writer, args []string) error {
		root := build()
		root.SilenceErrors, root.SilenceUsage = true, true
		root.CompletionOptions.DisableDefaultCmd = true
		root.SetOut(out)
		// Cobra takes nil to mean "read os.Args again".
		root.SetArgs(append([]string{}, args...))
		var helpErr error
		root.SetHelpFunc(func(cmd *cobra.Command, _ []string) {
			if help == nil {
				helpErr = axi.Write(out, Reference(cmd))
			} else {
				helpErr = help(cmd)
			}
		})
		// Cobra's default "help" command can print plain text and exit 0 for
		// missing topics. Resolve the full path before rendering anything.
		root.SetHelpCommand(&cobra.Command{
			Use: "help [command]", Short: "Show command help",
			RunE: func(_ *cobra.Command, path []string) error {
				target, rest, err := root.Find(path)
				if err != nil || len(rest) != 0 {
					return &operationError{Reference(root).Invalid("Unknown command " + strings.Join(path, " "))}
				}
				return target.Help()
			},
		})
		prepare(root)
		cmd, err := root.ExecuteC()
		if err == nil {
			return helpErr
		}
		var runErr *operationError
		if errors.As(err, &runErr) {
			return runErr.error
		}
		return Reference(cmd).Invalid(err.Error())
	}
}

// Keep application failures out of the parser diagnostic path. Only Run
// decides whether the wrapped error has a public, actionable message.
type operationError struct{ error }

type hook = func(*cobra.Command, []string) error

func operation(fn hook) hook {
	if fn == nil {
		return nil
	}
	return func(cmd *cobra.Command, args []string) error {
		if err := fn(cmd, args); err != nil {
			return &operationError{err}
		}
		return nil
	}
}

func prepare(c *cobra.Command) {
	validate := c.Args
	if validate == nil {
		validate = cobra.NoArgs
	}
	// Cobra normally checks required flags after pre-run hooks. Reject
	// incomplete input before a hook can contact a service.
	c.Args = func(cmd *cobra.Command, args []string) error {
		if err := validate(cmd, args); err != nil {
			return err
		}
		if err := cmd.ValidateRequiredFlags(); err != nil {
			return err
		}
		return cmd.ValidateFlagGroups()
	}
	if !c.Runnable() {
		// Make grouping commands validate unknown subcommands too.
		c.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
	}
	c.PersistentPreRunE = operation(c.PersistentPreRunE)
	c.PreRunE = operation(c.PreRunE)
	c.RunE = operation(c.RunE)
	c.PostRunE = operation(c.PostRunE)
	c.PersistentPostRunE = operation(c.PersistentPostRunE)
	for _, child := range c.Commands() {
		prepare(child)
	}
}

// Reference describes the selected command using its Cobra declarations.
func Reference(cmd *cobra.Command) axi.Reference {
	cmd.InitDefaultHelpFlag()
	ref := axi.Reference{Usage: cmd.UseLine(), Description: cmd.Short}
	if examples := strings.TrimSpace(cmd.Example); examples != "" {
		for _, line := range strings.Split(examples, "\n") {
			ref.Examples = append(ref.Examples, strings.TrimSpace(line))
		}
	}
	for _, child := range cmd.Commands() {
		if child.IsAvailableCommand() {
			ref.Commands = append(ref.Commands, child.Name()+"  "+child.Short)
		}
	}
	flags := func(f *pflag.Flag) {
		if f.Hidden || f.Deprecated != "" {
			return
		}
		name := "--" + f.Name
		if f.Shorthand != "" {
			name = "-" + f.Shorthand + ", " + name
		}
		detail := fmt.Sprintf("default %q", f.DefValue)
		if _, ok := f.Annotations[cobra.BashCompOneRequiredFlag]; ok {
			detail = "required"
		}
		ref.Flags = append(ref.Flags, fmt.Sprintf("%s  %s (%s)", name, f.Usage, detail))
	}
	cmd.LocalFlags().VisitAll(flags)
	cmd.InheritedFlags().VisitAll(flags)
	return ref
}
