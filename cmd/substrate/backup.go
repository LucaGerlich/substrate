package main

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/lucagerlich/substrate/internal/backup"
	"github.com/spf13/cobra"
)

func backupCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "backup [dir]",
		Short: "Create a backup of the site",
		Long:  "Creates a tar.gz archive containing site.toml, site.db, content/, media/, and theme/.",
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) > 0 {
				dir = args[0]
			}

			absDir, err := filepath.Abs(dir)
			if err != nil {
				return fmt.Errorf("backup: resolve path: %w", err)
			}

			output := fmt.Sprintf("substrate-backup-%s.tar.gz", time.Now().Format("20060102-150405"))
			if err := backup.Create(absDir, output); err != nil {
				return err
			}

			fmt.Printf("Backup created: %s\n", output)
			return nil
		},
	}

	restoreCmd := &cobra.Command{
		Use:   "restore <backup.tar.gz> [dir]",
		Short: "Restore a site from backup",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) > 1 {
				dir = args[1]
			}

			absDir, err := filepath.Abs(dir)
			if err != nil {
				return fmt.Errorf("restore: resolve path: %w", err)
			}

			if err := backup.Restore(args[0], absDir); err != nil {
				return err
			}

			fmt.Printf("Backup restored to: %s\n", absDir)
			return nil
		},
	}

	cmd.AddCommand(restoreCmd)
	return cmd
}
