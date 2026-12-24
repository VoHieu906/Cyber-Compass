package importer

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"slices"

	"cybercompass/internal/content/blocks"
	"cybercompass/internal/content/coursemap"
	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/storage"
)

// Importer writes the curriculum from a content tree.
type Importer struct {
	db     *sql.DB
	blocks *blocks.Registry
	maps   *coursemap.Validator
	disk   storage.Disk
}

func New(db *sql.DB, reg *blocks.Registry, disk storage.Disk) *Importer {
	return &Importer{db: db, blocks: reg, maps: coursemap.NewValidator(reg.Schemas()), disk: disk}
}

// Report says what an import did.
type Report struct {
	Domains, Topics, Careers int
	Courses, LessonsWritten  int
	Posts, PostsWritten      int
	Skipped                  []string // lessons and posts edited in the admin
	Archived                 []string // lessons and posts that left the files
	GraphsSkipped            []string // course maps saved in the admin
	CoursesSkipped           []string // courses written in the admin: their metadata, skills and prerequisites
	Warnings                 []string // course map issues (nothing refused)
	MediaRestored            int      // images written again because their file was missing from the disk
}

// Import reads every curriculum file from fsys, validates all of it and writes it in one
// transaction, or writes nothing and returns the problems. force overwrites lessons, posts and
// course maps edited in the admin (content:import --force).
func (im *Importer) Import(ctx context.Context, fsys fs.FS, force bool) (*Report, error) {
	c, err := read(fsys, im.blocks.Schemas())
	if err != nil {
		return nil, err
	}
	if problems := c.checkReferences(); len(problems) > 0 {
		return nil, problems
	}
	report := &Report{Domains: len(c.domains.Domains), Topics: len(c.topics.Topics), Careers: len(c.careers.Careers)}
	tx, err := im.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	q := store.New(tx)
	media := &fileMedia{fsys: fsys, pending: map[string]pendingMedia{}}

	if err := writeDomains(ctx, q, c.domains); err != nil {
		return nil, err
	}
	courses, err := im.prepareCourses(ctx, q, c, media)
	if err != nil {
		return nil, err
	}
	report.Warnings = mapWarnings(courses)
	if err := media.store(ctx, q, im.disk); err != nil {
		return nil, err
	}
	waiting, err := q.LessonsWaitingToBeAnnounced(ctx)
	if err != nil {
		return nil, err
	}
	if err := im.writeCourses(ctx, q, courses, force, report); err != nil {
		return nil, err
	}
	if err := markAnnounced(ctx, q, waiting); err != nil {
		return nil, err
	}
	if err := writeTopics(ctx, q, c.topics); err != nil {
		return nil, err
	}
	if err := writeCareers(ctx, q, c.careers); err != nil {
		return nil, err
	}
	posts, err := im.preparePosts(ctx, q, c, media)
	if err != nil {
		return nil, err
	}
	if err := media.store(ctx, q, im.disk); err != nil {
		return nil, err
	}
	if err := writePosts(ctx, q, posts, force, report); err != nil {
		return nil, err
	}
	report.MediaRestored = media.restored
	return report, tx.Commit()
}

// markAnnounced: an import tells nobody about the lessons it makes visible, and leaves those already
// waiting for the next publish action (an interrupted run in the admin) as they are.
func markAnnounced(ctx context.Context, q *store.Queries, waiting []uint64) error {
	visible, err := q.LessonsWaitingToBeAnnounced(ctx)
	if err != nil {
		return err
	}
	shown := slices.DeleteFunc(visible, func(id uint64) bool { return slices.Contains(waiting, id) })
	if len(shown) == 0 {
		return nil
	}
	return q.MarkLessonsAnnounced(ctx, shown)
}

func at(format string, args ...any) string { return fmt.Sprintf(format, args...) }
