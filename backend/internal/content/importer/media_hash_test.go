package importer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"cybercompass/internal/platform/storage"
)

// brokenDisk is a storage that cannot read one file, though the file is there.
type brokenDisk struct {
	storage.Disk
	path string
}

var errStorage = errors.New("storage: 503")

func (disk brokenDisk) Get(ctx context.Context, path string) ([]byte, error) {
	if path == disk.path {
		return nil, errStorage
	}
	return disk.Disk.Get(ctx, path)
}

// A storage error is not a missing file: the run stops and names the file, what was done stays, and
// the next run finishes.
func TestHashMediaStopsAtAStorageErrorAndGoesOnNextTime(t *testing.T) {
	im, db := importer(t)
	ctx := context.Background()
	const rows = `path IN ('lesson-media/first.webp', 'lesson-media/second.webp', 'lesson-media/third.webp')`
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM lesson_media WHERE ` + rows) })
	for _, name := range []string{"first", "second", "third"} {
		path := "lesson-media/" + name + ".webp"
		if err := im.disk.Put(ctx, path, []byte(name), "image/webp"); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO lesson_media (uuid, path, alt, width, height, size_bytes) VALUES (UUID(), ?, 'A', 64, 64, 1)`, path); err != nil {
			t.Fatal(err)
		}
	}
	const without = `SELECT COALESCE(GROUP_CONCAT(path ORDER BY id), '') FROM lesson_media WHERE content_sha256 IS NULL AND ` + rows

	done, err := HashMedia(ctx, db, brokenDisk{im.disk, "lesson-media/second.webp"})
	if !errors.Is(err, errStorage) || !strings.Contains(err.Error(), "lesson-media/second.webp") {
		t.Fatalf("the error should name the file: %v", err)
	}
	if done == nil || done.Hashed == 0 {
		t.Errorf("the report should say what was done before the error: %+v", done)
	}
	if got := scalar[string](t, db, without); got != "lesson-media/second.webp,lesson-media/third.webp" {
		t.Errorf("after the error these have no hash: %q", got)
	}
	if _, err := HashMedia(ctx, db, im.disk); err != nil {
		t.Fatal(err)
	}
	if got := scalar[string](t, db, without); got != "" {
		t.Errorf("after the next run these have no hash: %q", got)
	}
}

// F21, D123: rows from before the column get their hash; a row without its file stays empty until the file is back.
func TestHashMediaFillsOldRowsAndListsMissingFiles(t *testing.T) {
	im, db := importer(t)
	ctx := context.Background()
	fsys := tree("hash", [][2]string{{"hash-a", "Intro"}, {"hash-b", "Intro"}})
	withImage(fsys, "hash", "media/one.png")
	if _, err := im.Import(ctx, fsys, false); err != nil {
		t.Fatal(err)
	}
	const hashOf = `SELECT COALESCE(content_sha256, '') FROM lesson_media WHERE source = 'media/one.png'`
	path := scalar[string](t, db, `SELECT path FROM lesson_media WHERE source = 'media/one.png'`)
	file, err := im.disk.Get(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(file)
	want := hex.EncodeToString(sum[:])
	if got := scalar[string](t, db, hashOf); got != want {
		t.Fatalf("an import stores the hash: %q", got)
	}

	if _, err := db.Exec(`UPDATE lesson_media SET content_sha256 = NULL WHERE source = 'media/one.png'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO lesson_media (uuid, path, alt, width, height, size_bytes) VALUES (UUID(), 'lesson-media/gone.webp', 'Gone', 64, 64, 1)`); err != nil {
		t.Fatal(err)
	}
	for run, hashed := range []int{1, 0} {
		report, err := HashMedia(ctx, db, im.disk)
		if err != nil || report.Hashed != hashed || len(report.Missing) != 1 || !strings.HasSuffix(report.Missing[0], "lesson-media/gone.webp") {
			t.Fatalf("run %d: %+v %v", run+1, report, err)
		}
	}
	if got := scalar[string](t, db, hashOf); got != want {
		t.Errorf("got %q", got)
	}
	if got := scalar[int](t, db, `SELECT COUNT(*) FROM lesson_media WHERE content_sha256 IS NULL`); got != 1 {
		t.Errorf("%d rows without a hash", got)
	}

	// An import that brings a lost file back also fills the hash it could not have.
	if err := im.disk.Delete(ctx, path); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE lesson_media SET content_sha256 = NULL WHERE source = 'media/one.png'`); err != nil {
		t.Fatal(err)
	}
	if _, err := im.Import(ctx, fsys, false); err != nil {
		t.Fatal(err)
	}
	if got := scalar[string](t, db, hashOf); got != want {
		t.Errorf("after the restore: %q", got)
	}
}
