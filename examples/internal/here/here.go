// Package here holds application logic shared by the two example CLIs.
package here

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	axi "github.com/tylergannon/axolotl"
)

const Description = "Show the current directory"
const FormatHelp = "Output format (toon or json)"
const ReferenceHelp = "Show the complete reference"

func Show(out io.Writer, base, help bool, format string) error {
	write := func(value any) error { return axi.Write(out, value) }
	switch format {
	case "toon":
	case "json":
		write = json.NewEncoder(out).Encode
	default:
		return axi.Usage("Unknown format "+format, "Use --format toon or --format json")
	}
	path, err := os.Getwd()
	if err != nil {
		return axi.Failure("Cannot read the current directory", "Change to an accessible directory and retry here")
	}
	if base {
		return write(struct {
			Directory string `json:"directory"`
		}{filepath.Base(path)})
	}
	identity, err := axi.Identify(Description)
	if err != nil {
		return err
	}
	view := struct {
		Bin         string   `json:"bin"`
		Description string   `json:"description"`
		Directory   string   `json:"directory"`
		Basename    string   `json:"basename"`
		Help        []string `json:"help,omitempty"`
		Manual      string   `json:"manual,omitempty"`
	}{Bin: identity.Bin, Description: identity.Description, Directory: path, Basename: filepath.Base(path)}
	if format == "json" {
		return write(view)
	}
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	// Quote the actual executable as one shell word so the hint works off PATH.
	command := "'" + strings.ReplaceAll(bin, "'", "'\\''") + "'"
	view.Help = []string{command + " --format json"}
	if help {
		view.Manual = command + " --manual"
	}
	return write(view)
}
