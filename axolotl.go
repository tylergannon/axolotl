// Package axolotl implements the process boundary of an agent-facing CLI.
// Call Run once with os.Args. Every argument is logged, so keep secrets off argv.
package axolotl

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/toon-format/toon-go"
)

// Handler receives stdout and arguments without the executable name.
type Handler func(out io.Writer, args []string) error

// Run records argv before parsing and the exit status on normal return.
// Bare version probes bypass command construction. Logging is best effort.
func Run(argv []string, version string, out io.Writer, handle Handler) int {
	return RunStatus(argv, func() int { return dispatch(argv, version, out, handle) })
}

// RunStatus records an invocation around an existing CLI entry point.
// The caller owns parsing, output, and the returned status. Pass the original
// argv, and return from run so the ledger can record its result.
func RunStatus(argv []string, run func() int) int {
	attempt, _ := record(argv, true)
	if attempt != nil {
		defer attempt.file.Close()
	}
	status := run()
	if attempt != nil {
		attempt.complete(status)
	}
	return status
}

func dispatch(argv []string, version string, out io.Writer, handle Handler) int {
	args := argv
	if len(args) > 0 {
		args = args[1:]
	}
	if len(args) == 1 {
		switch args[0] {
		case "-v", "-V", "--version":
			if _, err := fmt.Fprintln(out, version); err != nil {
				return 1
			}
			return 0
		}
	}
	err := handle(out, args)
	if err == nil {
		return 0
	}
	var p *problem
	if !errors.As(err, &p) {
		p = &problem{1, "Command failed", "Check the input and retry"}
	}
	if Write(out, struct {
		Error string `toon:"error"`
		Help  string `toon:"help"`
	}{p.message, p.help}) != nil {
		return 1
	}
	return p.code
}

type problem struct {
	code          int
	message, help string
}

func (p *problem) Error() string { return p.message }

// Usage describes a correctable input error (exit 2).
func Usage(message, help string) error { return &problem{2, message, help} }

// Failure describes a user-facing operational error (exit 1).
func Failure(message, help string) error { return &problem{1, message, help} }

// Write emits TOON using toon or json struct tags.
func Write(out io.Writer, value any) error {
	data, err := toon.Marshal(value)
	if err != nil {
		return err
	}
	_, err = out.Write(append(data, '\n'))
	return err
}

// ToolIdentity is the display identity of the running executable.
type ToolIdentity struct {
	Bin         string `json:"bin"`
	Description string `json:"description"`
}

// Identify returns identity fields for composing a response in any format.
func Identify(description string) (ToolIdentity, error) {
	bin, err := os.Executable()
	if err != nil {
		return ToolIdentity{}, err
	}
	bin, err = filepath.Abs(bin)
	if err != nil {
		return ToolIdentity{}, err
	}
	home := os.Getenv("HOME")
	if filepath.IsAbs(home) {
		home = filepath.Clean(home)
		if !strings.HasPrefix(bin, home+string(os.PathSeparator)) {
			if resolved, err := filepath.EvalSymlinks(home); err == nil {
				home = resolved
			}
		}
		if strings.HasPrefix(bin, home+string(os.PathSeparator)) {
			bin = "~" + bin[len(home):]
		}
	}
	return ToolIdentity{bin, description}, nil
}

// Home writes the TOON identity prefix. Follow with Write for live, top-level data.
func Home(out io.Writer, description string) error {
	identity, err := Identify(description)
	if err != nil {
		return err
	}
	return Write(out, identity)
}

// Reference is the command-local help shared by both adapters.
type Reference struct {
	Usage       string   `toon:"usage"`
	Description string   `toon:"description,omitempty"`
	Commands    []string `toon:"commands,omitempty"`
	Flags       []string `toon:"flags,omitempty"`
	Examples    []string `toon:"examples,omitempty"`
}

// Invalid includes valid options directly in the diagnostic.
func (r Reference) Invalid(message string) error {
	help := []string{r.Usage}
	help = append(help, r.Commands...)
	help = append(help, r.Flags...)
	return Usage(message, strings.Join(help, "\n"))
}
