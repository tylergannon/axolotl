package main

import (
	"io"
	"os"

	axi "github.com/tylergannon/axolotl"
	"github.com/tylergannon/axolotl/axiflag"
	"github.com/tylergannon/axolotl/examples/internal/here"
)

func main() {
	os.Exit(axi.Run(os.Args, "1.0.0", os.Stdout, run))
}

func run(out io.Writer, args []string) error {
	cmd := axiflag.New("here [--base]", here.Description)
	cmd.Examples = []string{"here", "here --base"}
	base := cmd.Bool("base", false, "Show only the last component")
	cmd.Run = func(out io.Writer, _ []string) error {
		return here.Show(out, *base)
	}
	return cmd.Execute(out, args)
}
