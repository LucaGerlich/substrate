package gitops

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInit_CreatesRepo(t *testing.T) {
	dir := t.TempDir()

	repo, err := Init(dir)

	require.NoError(t, err)
	assert.NotNil(t, repo)

	gitDir := filepath.Join(dir, ".git")
	info, err := os.Stat(gitDir)
	require.NoError(t, err)
	assert.True(t, info.IsDir(), ".git should be a directory")
}

func TestInit_ExistingRepo(t *testing.T) {
	dir := t.TempDir()

	_, err := Init(dir)
	require.NoError(t, err)

	_, err = Init(dir)
	assert.Error(t, err, "Init on an already-initialized repo should return an error")
}

func TestOpen_ExistingRepo(t *testing.T) {
	dir := t.TempDir()

	_, err := Init(dir)
	require.NoError(t, err)

	repo, err := Open(dir)

	require.NoError(t, err)
	assert.NotNil(t, repo)
}

func TestOpen_NoRepo(t *testing.T) {
	dir := t.TempDir()

	_, err := Open(dir)
	assert.Error(t, err, "Open on an empty directory should return an error")
}

func TestInitOrOpen_NewDir(t *testing.T) {
	dir := t.TempDir()

	repo, err := InitOrOpen(dir)

	require.NoError(t, err)
	assert.NotNil(t, repo)

	gitDir := filepath.Join(dir, ".git")
	info, err := os.Stat(gitDir)
	require.NoError(t, err)
	assert.True(t, info.IsDir(), ".git should be a directory after InitOrOpen on new dir")
}

func TestInitOrOpen_ExistingRepo(t *testing.T) {
	dir := t.TempDir()

	_, err := Init(dir)
	require.NoError(t, err)

	repo, err := InitOrOpen(dir)

	require.NoError(t, err)
	assert.NotNil(t, repo)
}

func TestCommitAll_NewFiles(t *testing.T) {
	dir := t.TempDir()

	repo, err := Init(dir)
	require.NoError(t, err)

	err = os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("hello world"), 0644)
	require.NoError(t, err)

	err = repo.CommitAll("initial commit")
	require.NoError(t, err)

	head, err := repo.repo.Head()
	require.NoError(t, err)
	assert.Contains(t, head.Hash().String(), "", "HEAD should point to a valid commit hash")
	assert.NotEmpty(t, head.Hash().String())
}

func TestCommitAll_ModifiedFiles(t *testing.T) {
	dir := t.TempDir()

	repo, err := Init(dir)
	require.NoError(t, err)

	filePath := filepath.Join(dir, "hello.txt")
	err = os.WriteFile(filePath, []byte("hello world"), 0644)
	require.NoError(t, err)

	err = repo.CommitAll("first commit")
	require.NoError(t, err)

	firstHead, err := repo.repo.Head()
	require.NoError(t, err)

	err = os.WriteFile(filePath, []byte("hello world updated"), 0644)
	require.NoError(t, err)

	err = repo.CommitAll("second commit")
	require.NoError(t, err)

	secondHead, err := repo.repo.Head()
	require.NoError(t, err)

	assert.NotEqual(t, firstHead.Hash().String(), secondHead.Hash().String(),
		"second commit should produce a different hash")
}

func TestCommitAll_NoChanges(t *testing.T) {
	dir := t.TempDir()

	repo, err := Init(dir)
	require.NoError(t, err)

	err = os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("hello"), 0644)
	require.NoError(t, err)

	err = repo.CommitAll("initial commit")
	require.NoError(t, err)

	err = repo.CommitAll("should be a no-op")
	assert.NoError(t, err, "CommitAll on a clean repo should return nil, not an error")
}

func TestIsClean_CleanRepo(t *testing.T) {
	dir := t.TempDir()

	repo, err := Init(dir)
	require.NoError(t, err)

	err = os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("hello"), 0644)
	require.NoError(t, err)

	err = repo.CommitAll("initial commit")
	require.NoError(t, err)

	clean, err := repo.IsClean()
	require.NoError(t, err)
	assert.True(t, clean, "repo should be clean after committing all files")
}

func TestIsClean_DirtyRepo(t *testing.T) {
	dir := t.TempDir()

	repo, err := Init(dir)
	require.NoError(t, err)

	err = os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("hello"), 0644)
	require.NoError(t, err)

	clean, err := repo.IsClean()
	require.NoError(t, err)
	assert.False(t, clean, "repo should be dirty after adding a file without committing")
}
