package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitCmd_CreatesStructure(t *testing.T) {
	dir := t.TempDir()
	siteDir := filepath.Join(dir, "mysite")

	cmd := initCmd()
	cmd.SetArgs([]string{siteDir})
	err := cmd.Execute()
	require.NoError(t, err)

	expectedDirs := []string{
		"content",
		"media",
		"theme",
		"theme/static",
		"capabilities",
		"skills",
		".git",
	}
	for _, d := range expectedDirs {
		info, statErr := os.Stat(filepath.Join(siteDir, d))
		require.NoError(t, statErr, "expected directory %s to exist", d)
		assert.True(t, info.IsDir(), "expected %s to be a directory", d)
	}
}

func TestInitCmd_DefaultSiteToml(t *testing.T) {
	dir := t.TempDir()
	siteDir := filepath.Join(dir, "mysite")

	cmd := initCmd()
	cmd.SetArgs([]string{siteDir})
	err := cmd.Execute()
	require.NoError(t, err)

	data, readErr := os.ReadFile(filepath.Join(siteDir, "site.toml"))
	require.NoError(t, readErr)

	content := string(data)
	assert.Contains(t, content, "format_version")
	assert.Contains(t, content, "My Site")
}

func TestInitCmd_CustomTitle(t *testing.T) {
	dir := t.TempDir()
	siteDir := filepath.Join(dir, "mysite")

	cmd := initCmd()
	cmd.SetArgs([]string{siteDir, "--title", "My Blog"})
	err := cmd.Execute()
	require.NoError(t, err)

	data, readErr := os.ReadFile(filepath.Join(siteDir, "site.toml"))
	require.NoError(t, readErr)
	assert.Contains(t, string(data), "My Blog")
}

func TestInitCmd_CustomDomain(t *testing.T) {
	dir := t.TempDir()
	siteDir := filepath.Join(dir, "mysite")

	cmd := initCmd()
	cmd.SetArgs([]string{siteDir, "--domain", "example.com"})
	err := cmd.Execute()
	require.NoError(t, err)

	data, readErr := os.ReadFile(filepath.Join(siteDir, "site.toml"))
	require.NoError(t, readErr)
	assert.Contains(t, string(data), "example.com")
}

func TestInitCmd_GitInitialized(t *testing.T) {
	dir := t.TempDir()
	siteDir := filepath.Join(dir, "mysite")

	cmd := initCmd()
	cmd.SetArgs([]string{siteDir})
	err := cmd.Execute()
	require.NoError(t, err)

	gitDir := filepath.Join(siteDir, ".git")
	info, statErr := os.Stat(gitDir)
	require.NoError(t, statErr)
	assert.True(t, info.IsDir())
}

func TestInitCmd_InitialCommit(t *testing.T) {
	dir := t.TempDir()
	siteDir := filepath.Join(dir, "mysite")

	cmd := initCmd()
	cmd.SetArgs([]string{siteDir})
	err := cmd.Execute()
	require.NoError(t, err)

	// Use git log to verify there is exactly one commit.
	out, execErr := exec.Command("git", "-C", siteDir, "log", "--oneline").CombinedOutput()
	require.NoError(t, execErr, "git log failed: %s", string(out))

	lines := strings.TrimSpace(string(out))
	commits := strings.Split(lines, "\n")
	assert.Len(t, commits, 1)
	assert.Contains(t, lines, "initialize site")
}

func TestInitCmd_AlreadyInitialized(t *testing.T) {
	dir := t.TempDir()
	siteDir := filepath.Join(dir, "mysite")

	// First init.
	cmd1 := initCmd()
	cmd1.SetArgs([]string{siteDir})
	require.NoError(t, cmd1.Execute())

	// Write a custom file to verify it survives a second init.
	customFile := filepath.Join(siteDir, "content", "custom.md")
	require.NoError(t, os.WriteFile(customFile, []byte("# Custom"), 0o644))

	// Second init should not destroy existing content.
	cmd2 := initCmd()
	cmd2.SetArgs([]string{siteDir})
	require.NoError(t, cmd2.Execute())

	_, statErr := os.Stat(customFile)
	assert.NoError(t, statErr, "custom file should still exist after second init")
}

func TestInitCmd_DefaultContent(t *testing.T) {
	dir := t.TempDir()
	siteDir := filepath.Join(dir, "mysite")

	cmd := initCmd()
	cmd.SetArgs([]string{siteDir})
	err := cmd.Execute()
	require.NoError(t, err)

	expectedFiles := []string{
		"content/index.md",
		"content/posts/hello-world.md",
		"theme/base.html",
		"theme/index.html",
		"theme/list.html",
		"theme/single.html",
		"theme/static/style.css",
	}
	for _, f := range expectedFiles {
		_, statErr := os.Stat(filepath.Join(siteDir, f))
		assert.NoError(t, statErr, "expected file %s to exist", f)
	}
}

func TestInitCmd_GitignoreCreated(t *testing.T) {
	dir := t.TempDir()
	siteDir := filepath.Join(dir, "mysite")

	cmd := initCmd()
	cmd.SetArgs([]string{siteDir})
	err := cmd.Execute()
	require.NoError(t, err)

	data, readErr := os.ReadFile(filepath.Join(siteDir, ".gitignore"))
	require.NoError(t, readErr)

	content := string(data)
	assert.Contains(t, content, "site.db-wal")
	assert.Contains(t, content, "site.db-shm")
	assert.Contains(t, content, ".DS_Store")
}

func TestInitCmd_DefaultDir(t *testing.T) {
	dir := t.TempDir()

	// Change to temp dir and run init without arguments (defaults to ".").
	origDir, _ := os.Getwd()
	require.NoError(t, os.Chdir(dir))
	defer os.Chdir(origDir)

	cmd := initCmd()
	cmd.SetArgs([]string{})
	err := cmd.Execute()
	require.NoError(t, err)

	_, statErr := os.Stat(filepath.Join(dir, "site.toml"))
	assert.NoError(t, statErr, "site.toml should exist in current directory")
}
