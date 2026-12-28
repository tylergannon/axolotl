package main

import (
	"os"

	"github.com/spf13/cobra"
	axi "github.com/tylergannon/axolotl"
	"github.com/tylergannon/axolotl/axicobra"
	"github.com/tylergannon/axolotl/examples/internal/here"
)

func main() {
	os.Exit(axi.Run(os.Args, "1.0.0", os.Stdout, axicobra.Commands(root)))
}

func root() *cobra.Command {
	var base bool
	cmd := &cobra.Command{
		Use:     "here",
		Short:   here.Description,
		Example: "here\nhere --base",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return here.Show(cmd.OutOrStdout(), base)
		},
	}
	cmd.Flags().BoolVar(&base, "base", false, "Show only the last component")
	return cmd
}
