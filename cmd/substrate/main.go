package main

import (
	"os"

	"github.com/spf13/cobra"
)

var version = "dev"

func main() {
	root := &cobra.Command{
		Use:   "substrate",
		Short: "A single-binary CMS powered by Markdown and Git",
	}

	root.AddCommand(initCmd())
	root.AddCommand(upCmd())
	root.AddCommand(versionCmd())
	root.AddCommand(importCmd())
	root.AddCommand(backupCmd())

	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}
