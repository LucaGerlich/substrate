package gitops

import (
	"fmt"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// Repo wraps a go-git repository with its filesystem path.
type Repo struct {
	repo *git.Repository
	path string
}

// Init initialises a new git repository at path.
// Returns an error if a repository already exists.
func Init(path string) (*Repo, error) {
	r, err := git.PlainInit(path, false)
	if err != nil {
		return nil, fmt.Errorf("failed to init repo at %s: %w", path, err)
	}
	return &Repo{repo: r, path: path}, nil
}

// Open opens an existing git repository at path.
// Returns an error if no repository is found.
func Open(path string) (*Repo, error) {
	r, err := git.PlainOpen(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open repo at %s: %w", path, err)
	}
	return &Repo{repo: r, path: path}, nil
}

// InitOrOpen attempts to open a repository at path.
// If none exists, it initialises a new one instead.
func InitOrOpen(path string) (*Repo, error) {
	repo, err := Open(path)
	if err == nil {
		return repo, nil
	}

	repo, err = Init(path)
	if err != nil {
		return nil, fmt.Errorf("failed to init or open repo at %s: %w", path, err)
	}
	return repo, nil
}

// CommitAll stages every changed file in the worktree and creates a commit.
// If the worktree is clean, it returns nil without creating a commit.
func (r *Repo) CommitAll(message string) error {
	w, err := r.repo.Worktree()
	if err != nil {
		return fmt.Errorf("failed to get worktree: %w", err)
	}

	status, err := w.Status()
	if err != nil {
		return fmt.Errorf("failed to get worktree status: %w", err)
	}

	if status.IsClean() {
		return nil
	}

	for filePath := range status {
		if _, addErr := w.Add(filePath); addErr != nil {
			return fmt.Errorf("failed to stage file %s: %w", filePath, addErr)
		}
	}

	_, err = w.Commit(message, &git.CommitOptions{
		Author: &object.Signature{
			Name:  "Substrate",
			Email: "substrate@localhost",
			When:  time.Now(),
		},
	})
	if err != nil {
		return fmt.Errorf("failed to commit: %w", err)
	}

	return nil
}

// IsClean reports whether the worktree has no uncommitted changes.
func (r *Repo) IsClean() (bool, error) {
	w, err := r.repo.Worktree()
	if err != nil {
		return false, fmt.Errorf("failed to get worktree: %w", err)
	}

	status, err := w.Status()
	if err != nil {
		return false, fmt.Errorf("failed to get worktree status: %w", err)
	}

	return status.IsClean(), nil
}
