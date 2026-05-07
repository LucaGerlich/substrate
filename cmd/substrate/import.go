package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/lucagerlich/substrate/internal/importer"
	"github.com/spf13/cobra"
)

func importCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "import wordpress <export.xml> [dir]",
		Short: "Import content from a WordPress export file",
		Long:  "Parses a WordPress WXR export file and generates Markdown files with frontmatter.",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			exportFile := args[1]
			dir := "."
			if len(args) > 2 {
				dir = args[2]
			}

			absDir, err := filepath.Abs(dir)
			if err != nil {
				return fmt.Errorf("import: resolve path: %w", err)
			}

			f, err := os.Open(exportFile)
			if err != nil {
				return fmt.Errorf("import: open export file: %w", err)
			}
			defer f.Close()

			items, err := importer.ParseWXR(f)
			if err != nil {
				return err
			}

			contentDir := filepath.Join(absDir, "content")
			var imported, skipped int

			for _, item := range items {
				relPath, content := importer.ItemToMarkdown(item)
				destPath := filepath.Join(contentDir, relPath)

				// Create parent directories.
				if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
					return fmt.Errorf("import: create dir for %s: %w", relPath, err)
				}

				// Skip if file already exists.
				if _, statErr := os.Stat(destPath); statErr == nil {
					skipped++
					continue
				}

				if err := os.WriteFile(destPath, []byte(content), 0o644); err != nil {
					return fmt.Errorf("import: write %s: %w", relPath, err)
				}
				imported++
			}

			fmt.Printf("Imported %d items (%d skipped) to %s\n", imported, skipped, contentDir)
			return nil
		},
	}
}
