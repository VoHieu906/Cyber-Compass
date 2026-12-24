package importer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"

	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/storage"
)

// MediaCheck compares the media rows with the files of the uploads disk. It never changes either.
type MediaCheck struct {
	Rows    int
	Files   int
	Missing []string // media rows (uuid and path) whose file is not on the disk
	Orphans []string // files under lesson-media with no row
}

// CheckMedia lists the rows whose file is missing and the files no row names.
func CheckMedia(ctx context.Context, db *sql.DB, disk storage.Disk) (*MediaCheck, error) {
	rows, err := store.New(db).AllMediaPaths(ctx)
	if err != nil {
		return nil, err
	}
	files, err := disk.List(ctx, "lesson-media")
	if err != nil {
		return nil, err
	}
	onDisk := make(map[string]bool, len(files))
	for _, f := range files {
		onDisk[f] = true
	}
	out := &MediaCheck{Rows: len(rows), Files: len(files)}
	named := map[string]bool{}
	for _, r := range rows {
		named[r.Path] = true
		if !onDisk[r.Path] {
			out.Missing = append(out.Missing, r.Uuid+" "+r.Path)
		}
	}
	for _, f := range files {
		if !named[f] {
			out.Orphans = append(out.Orphans, f)
		}
	}
	sort.Strings(out.Orphans)
	return out, nil
}

// MediaHashes is what HashMedia did.
type MediaHashes struct {
	Hashed  int
	Missing []string // rows (uuid and path) without a file: they stay without a hash
}

// HashMedia fills the content hash of the rows that have none (D123). Running it again changes nothing more.
// An error comes with the report of what was done before it.
func HashMedia(ctx context.Context, db *sql.DB, disk storage.Disk) (*MediaHashes, error) {
	q := store.New(db)
	rows, err := q.MediaWithoutHash(ctx)
	if err != nil {
		return nil, err
	}
	out := &MediaHashes{}
	for _, row := range rows {
		file, err := disk.Get(ctx, row.Path)
		if errors.Is(err, storage.ErrNotFound) {
			out.Missing = append(out.Missing, row.Uuid+" "+row.Path)
			continue
		}
		if err != nil {
			return out, fmt.Errorf("%s: %w", row.Path, err)
		}
		if err := q.SetMediaHash(ctx, store.SetMediaHashParams{ContentSha256: documents.ContentHash(file), Uuid: row.Uuid}); err != nil {
			return out, err
		}
		out.Hashed++
	}
	return out, nil
}
