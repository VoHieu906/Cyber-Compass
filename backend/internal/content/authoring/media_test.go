package authoring

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"cybercompass/internal/content/blocks"
	"cybercompass/internal/platform/storage"
	"cybercompass/testkit"
)

type failingAudit struct{}

func (failingAudit) Record(context.Context, *sql.Tx, Entry) error { return errors.New("audit is down") }

// ARCHITECTURE §6.7 "Media": the row and its audit entry are one transaction, and when it fails
// the stored file is deleted, so a failed upload leaves no orphan on the disk or in the table.
func TestAFailedAuditDeletesTheStoredFile(t *testing.T) {
	db := testkit.NewDB(t)
	if _, err := db.Exec(`INSERT INTO users (name, email, password, role, created_at, updated_at) VALUES ('Admin', 'a@example.test', 'x', 'admin', NOW(), NOW())`); err != nil {
		t.Fatal(err)
	}
	var actor uint64
	if err := db.QueryRow(`SELECT id FROM users LIMIT 1`).Scan(&actor); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	svc := New(db, blocks.New(false), nil, failingAudit{}, nil, storage.Local{Root: root, BaseURL: "/storage"})

	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 100, 100))); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UploadMedia(context.Background(), actor, buf.Bytes(), "A picture"); err == nil {
		t.Fatal("the audit failure fails the upload")
	}
	files, _ := filepath.Glob(filepath.Join(root, "lesson-media", "*"))
	if len(files) != 0 {
		t.Errorf("the stored file is deleted: %v", files)
	}
	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM lesson_media`).Scan(&rows); err != nil || rows != 0 {
		t.Errorf("the row is rolled back: %d %v", rows, err)
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatal(err)
	}
}
