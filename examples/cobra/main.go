package main

import (
	"os"

	"github.com/spf13/cobra"
	axi "github.com/tylergannon/axolotl"
	"github.com/tylergannon/axolotl/axicobra"
	"github.com/tylergannon/axolotl/examples/internal/here"
)

func main() {
	handler := axicobra.CommandsWithHelp(root, func(cmd *cobra.Command) error {
		return here.Show(cmd.OutOrStdout(), false, true, "toon")
	})
	os.Exit(axi.Run(os.Args, "1.0.0", os.Stdout, handler))
}

func root() *cobra.Command {
	var base, manual bool
	var format string
	cmd := &cobra.Command{
		Use:     "here",
		Short:   here.Description,
		Example: "here\nhere --base\nhere --format json",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if manual {
				return axi.Write(cmd.OutOrStdout(), axicobra.Reference(cmd))
			}
			return here.Show(cmd.OutOrStdout(), base, false, format)
		},
	}
	cmd.Flags().BoolVar(&base, "base", false, "Show only the last component")
	cmd.Flags().BoolVar(&manual, "manual", false, here.ReferenceHelp)
	cmd.Flags().StringVar(&format, "format", "toon", here.FormatHelp)
	return cmd
}
