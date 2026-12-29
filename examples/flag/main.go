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
	if len(args) == 1 {
		switch args[0] {
		case "-h", "--help", "help":
			return here.Show(out, false, true, "toon")
		}
	}
	cmd := axiflag.New("here [--base] [--format toon|json] [--manual]", here.Description)
	cmd.Examples = []string{"here", "here --base", "here --format json"}
	base := cmd.Bool("base", false, "Show only the last component")
	format := cmd.String("format", "toon", here.FormatHelp)
	manual := cmd.Bool("manual", false, here.ReferenceHelp)
	cmd.Run = func(out io.Writer, _ []string) error {
		if *manual {
			return axi.Write(out, cmd.Reference())
		}
		return here.Show(out, *base, false, *format)
	}
	return cmd.Execute(out, args)
}
