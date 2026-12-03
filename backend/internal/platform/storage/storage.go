// Package storage keeps uploaded and imported files on a disk: a local directory in development,
// S3 in production (the S3 disk arrives with F8 Phase 2b). Paths are slash-separated and relative
// to the disk; a path never leaves its root.
package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Disk is a place for files addressed by relative paths.
type Disk interface {
	Put(ctx context.Context, name string, data []byte, contentType string) error
	Delete(ctx context.Context, name string) error
	// Get reads a file back (a package export bundles the images it names); ErrNotFound when there is none.
	Get(ctx context.Context, name string) ([]byte, error)
	// URL is where browsers load the file from.
	URL(name string) string
}

// Local stores files under Root and serves them from BaseURL (the API's /storage/ path in
// development).
type Local struct {
	Root    string
	BaseURL string
}

func (l Local) full(name string) (string, error) {
	clean := path.Clean("/" + name)
	if clean == "/" || strings.Contains(name, "\\") {
		return "", fmt.Errorf("storage: invalid path %q", name)
	}
	return filepath.Join(l.Root, filepath.FromSlash(clean[1:])), nil
}

func (l Local) Put(_ context.Context, name string, data []byte, _ string) error {
	full, err := l.full(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		return err
	}
	return os.WriteFile(full, data, 0o600)
}

func (l Local) Delete(_ context.Context, name string) error {
	full, err := l.full(name)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (l Local) Get(_ context.Context, name string) ([]byte, error) {
	full, err := l.full(name)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(full) //nolint:gosec // validated by full
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	return b, err
}

func (l Local) URL(name string) string {
	return strings.TrimRight(l.BaseURL, "/") + "/" + strings.TrimLeft(path.Clean("/"+name), "/")
}
