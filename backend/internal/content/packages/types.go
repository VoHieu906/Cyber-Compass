// Package packages is the content package pipeline for lessons and posts (ARCHITECTURE §6.9): a
// reader that turns a .ccpkg.json into an envelope, a planner that applies it to the working copy
// of each document it names and reports every problem precisely, an importer that stores the
// result as drafts through the editor's workflow, the exporter and the course overview. Zip
// bundles, transfers, course and lab packages are Phase 11c and plug in through Kind.
package packages

import (
	"context"

	"cybercompass/internal/content/store"
	"cybercompass/internal/platform/httpx"
)

// The package format and its limits (ARCHITECTURE §6.9; the AI guide's "Limits" table says the same).
const (
	Format           = "cybercompass.content"
	FormatVersion    = 1
	MaxDocumentBytes = 10 << 20 // a package file
	MaxPasteBytes    = 2 << 20  // a package pasted into the check box
	MaxDepth         = 64
	MaxOperations    = 200
	MaxDocuments     = 60 // lessons in one course package
	MaxIssues        = 100
	MaxGenerator     = 200
	MaxKeyLength     = 80
)

// Operations are the verbs of a `-sections` package.
var Operations = []string{"append", "insert_after", "insert_before", "replace", "remove"}

// SectionFields are the fields of a section in a package.
var SectionFields = []string{"key", "uuid", "type", "heading", "heading_level", "payload", "sources"}

// Document fields of a whole lesson and a whole post.
var (
	LessonDocumentFields = []string{"slug", "title", "minutes", "summary", "objectives", "takeaways", "resources", "sections", "architecture"}
	PostDocumentFields   = []string{"slug", "title", "summary", "tags", "cover", "sections"}
)

// Envelope is a package read from JSON, its envelope fields already checked.
type Envelope struct {
	Kind       string
	Generator  string
	Target     map[string]any
	Base       map[string]any
	Document   map[string]any // set for kinds whose body is `document`
	Operations []any          // set for kinds whose body is `operations`
	Documents  []any          // set for kinds whose body is `documents`
	Extra      map[string]any // the optional fields the kind adds (Kind.Extra) that the package holds
	Raw        map[string]any
}

// Kind is one kind of package. The reader checks the envelope against it; Plan applies a package
// of the kind (11c registers `course` and `lab` the same way).
type Kind struct {
	Name string
	// Target and Base are the keys the envelope's `target` and `base` may hold.
	Target, Base []string
	// Extra are the optional top-level fields besides the body (a course package's `course`, `chapters`, `graph`).
	Extra []string
	// Body is the one field that carries the content: "document", "operations" or "documents".
	Body string
	// ZipOnly refuses the kind in a json file (a course holds too much for one).
	ZipOnly bool
	Plan    func(ctx context.Context, run *Run) error
}

// Run is what a kind's Plan works with: one planning pass over one envelope.
type Run struct {
	S      *Service
	Q      *store.Queries
	Lock   bool // lock the documents' rows (an import), else read only (a check)
	Env    *Envelope
	Report *Report
	// Docs are the documents planned, in order; Import writes them.
	Docs []*DocPlan
	// Opts are the choices the person importing made; Course is what a `course` package does to the
	// course itself (nil for the other kinds).
	Opts   Options
	Course *coursePlan
	// Media is the images the package's zip brings (nil source for a json file).
	Media *mediaPlan
}

// Options are the choices of a person importing a package, apart from the package itself.
type Options struct {
	// ReplaceMap lets a course package replace a course map that was saved in the admin (D58);
	// without it that map is kept and the package's is skipped with a warning.
	ReplaceMap bool `json:"replace_map"`
}

// CourseReport is the preview of what a course package does to the course itself.
type CourseReport struct {
	Slug string `json:"slug"`
	// Action: create (a new, unpublished course), update, unchanged, skipped (a published course
	// keeps its metadata, D67) or none (the package carries no `course`).
	Action   string          `json:"action"`
	Fields   []string        `json:"fields"` // metadata fields that change
	Chapters []ChapterReport `json:"chapters"`
	Map      MapReport       `json:"map"`
}

// ChapterReport is one chapter a package names.
type ChapterReport struct {
	Title  string `json:"title"`
	Action string `json:"action"` // create or exists
}

// MapReport is what a package does to the course map.
type MapReport struct {
	// Action: none (no `graph`), create, replace, unchanged, or skip (saved in the admin and not replaced).
	Action string `json:"action"`
}

// Warning is something worth a person's attention that does not stop an import.
type Warning struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Change is what a package does to one section.
type Change struct {
	Change  string  `json:"change"` // added, replaced, removed, kept
	Key     string  `json:"key"`
	UUID    string  `json:"uuid"`
	Type    *string `json:"type"`
	Heading *string `json:"heading"`
}

// DocReport is the preview of one document.
type DocReport struct {
	Type        string         `json:"type"`
	Slug        string         `json:"slug"`
	Title       string         `json:"title"`
	ID          *uint64        `json:"id"`
	IsNew       bool           `json:"is_new"`
	Chapter     map[string]any `json:"chapter"`
	LockVersion uint32         `json:"lock_version"`
	Fingerprint *string        `json:"fingerprint"`
	Changes     []Change       `json:"changes"`
	// Fields and Breaking describe a lab (its definition holds answers, so fields are named only):
	// the fields the package sets or changes, and whether publishing would restart attempts (D75).
	Fields   []FieldChange `json:"fields,omitempty"`
	Breaking bool          `json:"breaking,omitempty"`
}

// FieldChange is a lab field a package adds or changes.
type FieldChange struct {
	Field  string `json:"field"`
	Change string `json:"change"` // added, changed
}

// Report is what a check answers (E19: `issues` replaces the former `errors`).
type Report struct {
	Kind       *string       `json:"kind"`
	Generator  *string       `json:"generator"`
	Valid      bool          `json:"valid"`
	Issues     []httpx.Issue `json:"issues"`
	MoreIssues int           `json:"more_issues"`
	Warnings   []Warning     `json:"warnings"`
	Documents  []DocReport   `json:"documents"`
	// Course is what a course package does to the course, its chapters and its map (null for other kinds).
	Course *CourseReport `json:"course"`
	// BrokenBlocks are the blocks the import keeps as broken in the drafts (D105); they do not make
	// the package invalid.
	BrokenBlocks []BrokenBlock `json:"broken_blocks,omitempty"`

	all []httpx.Issue
}

func (r *Report) add(is ...httpx.Issue) { r.all = append(r.all, is...) }

func (r *Report) warn(path, code, message string) {
	r.Warnings = append(r.Warnings, Warning{Path: path, Code: code, Message: message})
}

// finish cuts the issues to MaxIssues and settles `valid`.
func (r *Report) finish() {
	r.Valid = len(r.all) == 0
	r.Issues = r.all
	if len(r.Issues) > MaxIssues {
		r.MoreIssues = len(r.Issues) - MaxIssues
		r.Issues = r.Issues[:MaxIssues]
	}
	if r.Issues == nil {
		r.Issues = []httpx.Issue{}
	}
	if r.Warnings == nil {
		r.Warnings = []Warning{}
	}
	if r.Documents == nil {
		r.Documents = []DocReport{}
	}
}

// BrokenBlock is a block imported as broken: its document ("lesson:<slug>"), its 0-based place in
// the document's sections after the import, its key, its place in the package, its type, and why
// (issues at package paths, with expected, found and an example like any issue).
type BrokenBlock struct {
	Document string        `json:"document"`
	Index    int           `json:"index"`
	Key      string        `json:"key"`
	Path     string        `json:"path"`
	Type     string        `json:"type"`
	Issues   []httpx.Issue `json:"issues"`
}
