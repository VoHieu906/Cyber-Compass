package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Blobs holds the files of content transfers between steps (D70, ARCHITECTURE §6.10): the private
// `transfers` bucket in production, a local directory in development. On S3 the browser sends the
// parts straight to presigned URLs (a multipart upload); on a local disk the API takes them. Keys
// are slash-separated and relative to the root, like Disk's paths.
type Blobs interface {
	// Mode is "s3" or "chunked": how a client sends the parts.
	Mode() string
	// Start begins an upload of key in parts: on S3 an upload id and one presigned PUT url per part;
	// locally nothing (empty id, no urls).
	Start(ctx context.Context, key string, parts int) (uploadID string, urls []string, err error)
	// PutPart stores one part (chunked mode only).
	PutPart(ctx context.Context, key string, n int, data []byte) error
	// Complete joins the parts into key. etags are what the S3 part PUTs returned, by part number
	// (index 0 is part 1); locally the stored parts are read instead and then removed.
	Complete(ctx context.Context, key, uploadID string, parts int, etags []string) error
	// Size is the stored size of key; ErrNotFound when there is none.
	Size(ctx context.Context, key string) (int64, error)
	// Open reads key; ErrNotFound when there is none.
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	// PutFile stores a local file under key.
	PutFile(ctx context.Context, key, file string) error
	// Remove deletes key and, locally, its whole folder (the parts). An unfinished S3 upload is aborted
	// when uploadID is not empty. Removing what is not there is not an error.
	Remove(ctx context.Context, key, uploadID string) error
	// DownloadURL is a presigned, short-lived link to key named as filename; ok is false when the disk
	// has none (the API then serves the file itself).
	DownloadURL(ctx context.Context, key, filename string, ttl time.Duration) (url string, ok bool, err error)
}

// ErrNotFound is a key with no file.
var ErrNotFound = errors.New("storage: not found")

// ErrBadParts is a multipart upload the store refuses to assemble: a part under the minimum size (all
// but the last), one that was not uploaded or whose ETag differs, or an upload that no longer exists.
var ErrBadParts = errors.New("storage: the parts cannot be assembled")

// LocalBlobs keeps transfer files under Root (api, worker and scheduler share the directory on one machine).
type LocalBlobs struct{ Root string }

func (l LocalBlobs) full(key string) (string, error) {
	clean := path.Clean("/" + key)
	if clean == "/" || strings.Contains(key, "\\") {
		return "", fmt.Errorf("storage: invalid path %q", key)
	}
	return filepath.Join(l.Root, filepath.FromSlash(clean[1:])), nil
}

func (l LocalBlobs) partPath(key string, n int) (string, error) {
	return l.full(path.Dir(key) + "/parts/" + strconv.Itoa(n))
}

// Mode implements Blobs.
func (LocalBlobs) Mode() string { return "chunked" }

// Start implements Blobs.
func (LocalBlobs) Start(context.Context, string, int) (string, []string, error) { return "", nil, nil }

// PutPart implements Blobs.
func (l LocalBlobs) PutPart(_ context.Context, key string, n int, data []byte) error {
	p, err := l.partPath(key, n)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}

// Complete implements Blobs.
func (l LocalBlobs) Complete(_ context.Context, key, _ string, parts int, _ []string) error {
	dst, err := l.full(key)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) //nolint:gosec // validated by full
	if err != nil {
		return err
	}
	for n := 1; n <= parts; n++ {
		p, err := l.partPath(key, n)
		if err != nil {
			_ = out.Close()
			return err
		}
		in, err := os.Open(p) //nolint:gosec // validated by partPath
		if err != nil {
			_ = out.Close()
			return fmt.Errorf("part %d: %w", n, ErrNotFound)
		}
		_, err = io.Copy(out, in)
		_ = in.Close()
		if err != nil {
			_ = out.Close()
			return err
		}
	}
	if err := out.Close(); err != nil {
		return err
	}
	pdir, _ := l.partPath(key, 0)
	return os.RemoveAll(filepath.Dir(pdir))
}

// Size implements Blobs.
func (l LocalBlobs) Size(_ context.Context, key string) (int64, error) {
	p, err := l.full(key)
	if err != nil {
		return 0, err
	}
	st, err := os.Stat(p)
	if errors.Is(err, os.ErrNotExist) || (err == nil && st.IsDir()) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	return st.Size(), nil
}

// Open implements Blobs.
func (l LocalBlobs) Open(_ context.Context, key string) (io.ReadCloser, error) {
	p, err := l.full(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p) //nolint:gosec // validated by full
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	return f, err
}

// PutFile implements Blobs.
func (l LocalBlobs) PutFile(_ context.Context, key, file string) error {
	dst, err := l.full(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	in, err := os.Open(file) //nolint:gosec // the caller's own temporary file
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) //nolint:gosec // validated by full
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// Remove implements Blobs.
func (l LocalBlobs) Remove(_ context.Context, key, _ string) error {
	dir, err := l.full(path.Dir(key))
	if err != nil || path.Dir(key) == "." {
		return err
	}
	return os.RemoveAll(dir)
}

// DownloadURL implements Blobs: a local disk has no presigned links.
func (LocalBlobs) DownloadURL(context.Context, string, string, time.Duration) (string, bool, error) {
	return "", false, nil
}
