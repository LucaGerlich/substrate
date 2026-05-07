package backup

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// excludeDirs lists directories that should not be included in backups.
var excludeDirs = map[string]bool{
	".git":         true,
	".certs":       true,
	"node_modules": true,
}

// includePaths lists the top-level items to include in backups.
var includePaths = []string{
	"site.toml",
	"site.db",
	"content",
	"media",
	"theme",
}

// Create creates a tar.gz backup of the site directory.
// It includes site.toml, site.db, content/, media/, and theme/.
func Create(siteDir, outputPath string) error {
	outFile, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("backup: create output file: %w", err)
	}
	defer outFile.Close()

	gzWriter := gzip.NewWriter(outFile)
	defer gzWriter.Close()

	tarWriter := tar.NewWriter(gzWriter)
	defer tarWriter.Close()

	for _, name := range includePaths {
		srcPath := filepath.Join(siteDir, name)
		info, err := os.Stat(srcPath)
		if os.IsNotExist(err) {
			continue // Skip items that don't exist.
		}
		if err != nil {
			return fmt.Errorf("backup: stat %s: %w", name, err)
		}

		if info.IsDir() {
			if err := addDirToTar(tarWriter, siteDir, name); err != nil {
				return fmt.Errorf("backup: add dir %s: %w", name, err)
			}
		} else {
			if err := addFileToTar(tarWriter, siteDir, name); err != nil {
				return fmt.Errorf("backup: add file %s: %w", name, err)
			}
		}
	}

	return nil
}

// Restore extracts a tar.gz backup to the target directory.
func Restore(backupPath, targetDir string) error {
	inFile, err := os.Open(backupPath)
	if err != nil {
		return fmt.Errorf("restore: open backup: %w", err)
	}
	defer inFile.Close()

	gzReader, err := gzip.NewReader(inFile)
	if err != nil {
		return fmt.Errorf("restore: gzip reader: %w", err)
	}
	defer gzReader.Close()

	tarReader := tar.NewReader(gzReader)

	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("restore: read tar entry: %w", err)
		}

		// Prevent path traversal.
		cleanName := filepath.Clean(header.Name)
		if strings.HasPrefix(cleanName, "..") {
			return fmt.Errorf("restore: invalid path in archive: %s", header.Name)
		}

		targetPath := filepath.Join(targetDir, cleanName)

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(targetPath, 0o755); err != nil {
				return fmt.Errorf("restore: create dir %s: %w", cleanName, err)
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
				return fmt.Errorf("restore: create parent dir for %s: %w", cleanName, err)
			}
			outFile, err := os.Create(targetPath)
			if err != nil {
				return fmt.Errorf("restore: create file %s: %w", cleanName, err)
			}
			if _, err := io.Copy(outFile, tarReader); err != nil {
				outFile.Close()
				return fmt.Errorf("restore: write file %s: %w", cleanName, err)
			}
			outFile.Close()
		}
	}

	return nil
}

// addDirToTar recursively adds a directory and its contents to the tar archive.
func addDirToTar(tw *tar.Writer, baseDir, relPath string) error {
	absPath := filepath.Join(baseDir, relPath)
	return filepath.Walk(absPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Check if this directory should be excluded.
		if info.IsDir() && excludeDirs[info.Name()] {
			return filepath.SkipDir
		}

		rel, err := filepath.Rel(baseDir, path)
		if err != nil {
			return fmt.Errorf("relative path: %w", err)
		}
		rel = filepath.ToSlash(rel)

		if info.IsDir() {
			header := &tar.Header{
				Name:     rel + "/",
				Mode:     0o755,
				Typeflag: tar.TypeDir,
			}
			return tw.WriteHeader(header)
		}

		return addFileToTar(tw, baseDir, rel)
	})
}

// addFileToTar adds a single file to the tar archive.
func addFileToTar(tw *tar.Writer, baseDir, relPath string) error {
	absPath := filepath.Join(baseDir, relPath)
	file, err := os.Open(absPath)
	if err != nil {
		return fmt.Errorf("open file: %w", err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("stat file: %w", err)
	}

	header := &tar.Header{
		Name:    filepath.ToSlash(relPath),
		Size:    info.Size(),
		Mode:    int64(info.Mode()),
		ModTime: info.ModTime(),
	}

	if err := tw.WriteHeader(header); err != nil {
		return fmt.Errorf("write header: %w", err)
	}

	if _, err := io.Copy(tw, file); err != nil {
		return fmt.Errorf("write content: %w", err)
	}

	return nil
}
