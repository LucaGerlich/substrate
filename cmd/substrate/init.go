package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/lucagerlich/substrate/defaults"
	"github.com/lucagerlich/substrate/internal/config"
	"github.com/lucagerlich/substrate/internal/gitops"
	"github.com/spf13/cobra"
)

func initCmd() *cobra.Command {
	var title string
	var domain string

	cmd := &cobra.Command{
		Use:   "init [dir]",
		Short: "Initialize a new Substrate site",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) > 0 {
				dir = args[0]
			}

			absDir, err := filepath.Abs(dir)
			if err != nil {
				return fmt.Errorf("resolve path: %w", err)
			}

			return runInit(absDir, title, domain)
		},
	}

	cmd.Flags().StringVar(&title, "title", "", "site title")
	cmd.Flags().StringVar(&domain, "domain", "", "site domain")
	return cmd
}

func runInit(dir, title, domain string) error {
	// 1. Create dir if not exists.
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create site directory: %w", err)
	}

	// 2. Create subdirectories.
	dirs := []string{
		"content",
		"media",
		"theme",
		filepath.Join("theme", "static"),
		"capabilities",
		"skills",
	}
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			return fmt.Errorf("create directory %s: %w", d, err)
		}
	}

	// 3. Copy files from defaults.FS to the site directory.
	if err := copyDefaults(dir); err != nil {
		return fmt.Errorf("copy defaults: %w", err)
	}

	// 4. Generate site.toml.
	if err := writeSiteToml(dir, title, domain); err != nil {
		return fmt.Errorf("write site.toml: %w", err)
	}

	// 5. Generate .gitignore.
	if err := writeGitignore(dir); err != nil {
		return fmt.Errorf("write .gitignore: %w", err)
	}

	// 6. Initialize git repo.
	repo, err := gitops.InitOrOpen(dir)
	if err != nil {
		return fmt.Errorf("git init: %w", err)
	}

	// 7. Initial commit.
	if err := repo.CommitAll("chore: initialize site"); err != nil {
		return fmt.Errorf("initial commit: %w", err)
	}

	fmt.Printf("Substrate site initialized at %s\n", dir)
	return nil
}

// copyDefaults walks the embedded defaults.FS and copies each file into dir.
// Existing files are not overwritten to avoid destroying user content.
func copyDefaults(dir string) error {
	return fs.WalkDir(defaults.FS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		destPath := filepath.Join(dir, path)

		if d.IsDir() {
			return os.MkdirAll(destPath, 0o755)
		}

		// Do not overwrite existing files.
		if _, statErr := os.Stat(destPath); statErr == nil {
			return nil
		}

		data, readErr := fs.ReadFile(defaults.FS, path)
		if readErr != nil {
			return fmt.Errorf("read embedded file %s: %w", path, readErr)
		}

		parentDir := filepath.Dir(destPath)
		if mkErr := os.MkdirAll(parentDir, 0o755); mkErr != nil {
			return fmt.Errorf("create parent dir for %s: %w", path, mkErr)
		}

		return os.WriteFile(destPath, data, 0o644)
	})
}

// writeSiteToml creates a site.toml with default config, optionally
// overriding title and domain from CLI flags.
func writeSiteToml(dir, title, domain string) error {
	tomlPath := filepath.Join(dir, "site.toml")

	// Do not overwrite an existing site.toml.
	if _, err := os.Stat(tomlPath); err == nil {
		return nil
	}

	cfg := config.DefaultConfig()
	if title != "" {
		cfg.Site.Title = title
	}
	if domain != "" {
		cfg.Site.Domain = domain
	}

	encoded, err := cfg.ToTOML()
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}

	return os.WriteFile(tomlPath, []byte(encoded), 0o644)
}

// writeGitignore creates a .gitignore in the site directory.
func writeGitignore(dir string) error {
	ignorePath := filepath.Join(dir, ".gitignore")

	// Do not overwrite an existing .gitignore.
	if _, err := os.Stat(ignorePath); err == nil {
		return nil
	}

	content := `# Substrate transient files
site.db-wal
site.db-shm
*.preview.db
.DS_Store
`
	return os.WriteFile(ignorePath, []byte(content), 0o644)
}
