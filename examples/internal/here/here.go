// Package here holds the application logic shared by the two example CLIs.
package here

import (
	"io"
	"os"
	"path/filepath"

	axi "github.com/tylergannon/axolotl"
)

const Description = "Show the current directory"

func Show(out io.Writer, base bool) error {
	path, err := os.Getwd()
	if err != nil {
		return axi.Failure("Cannot read the current directory", "Change to an accessible directory and retry here")
	}
	if base {
		path = filepath.Base(path)
	} else if err := axi.Home(out, Description); err != nil {
		return err
	}
	return axi.Write(out, struct {
		Directory string `json:"directory"`
	}{path})
}
