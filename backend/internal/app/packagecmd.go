package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"cybercompass/internal/content/packages"
	"cybercompass/internal/platform/httpx"
)

// PackageOptions is one `content:package` call: what to do, as which admin, and to what.
type PackageOptions struct {
	Action   string   // validate, import, export, overview
	As       string   // the email of the active admin an import or export is recorded for
	File     string   // the package file for validate and import; "-" reads standard input
	Lesson   string   // export: a lesson slug
	Post     string   // export: a post slug
	Lab      string   // export: a lab slug
	Sections []string // export: only these section keys or uuids
	Course   string   // overview: a course slug
	Chapter  int      // overview: only this chapter in full, by its number; 0 is the whole course
	JSON     bool     // overview: JSON instead of Markdown; validate and import: the report as JSON
	Out      string   // where an export or overview is written; empty is standard output
	// ReplaceMap: a course package may replace a course map that was saved in the admin.
	ReplaceMap bool
}

// Package runs the package commands of the content authoring flow (ARCHITECTURE §6.9): the same
// planner, importer and exporter as the admin routes, for an administrator working in a shell.
// A package with problems prints them one per line, ready to paste back to the chatbot, and the
// command fails; nothing is written then.
func (a *App) Package(ctx context.Context, o PackageOptions, in io.Reader, w io.Writer) error {
	svc, err := a.Services()
	if err != nil {
		return err
	}
	pk := svc.Packages
	switch o.Action {
	case "validate":
		src, closer, err := readSource(o.File, in)
		if err != nil {
			return err
		}
		defer closer()
		src.Options.ReplaceMap = o.ReplaceMap
		rep, err := pk.CheckSource(ctx, src)
		if err != nil {
			return err
		}
		return printReport(w, rep, o.JSON, "valid")
	case "import", "export", "overview":
	default:
		return fmt.Errorf("unknown action %q: use validate, import, export or overview", o.Action)
	}
	if o.As == "" {
		return errors.New("--as <admin email> is required: the change is recorded for that administrator")
	}
	actor, err := svc.Auth.ActiveAdminID(ctx, o.As)
	if err != nil {
		return fmt.Errorf("%s is not an active admin", o.As)
	}
	switch o.Action {
	case "import":
		src, closer, err := readSource(o.File, in)
		if err != nil {
			return err
		}
		defer closer()
		src.Options.ReplaceMap = o.ReplaceMap
		rep, err := pk.ImportSource(ctx, actor, src, nil, nil)
		var problem *httpx.Problem
		if errors.As(err, &problem) && rep != nil && !rep.Valid {
			_ = printReport(w, rep, o.JSON, "")
			return errors.New("the package has problems; nothing was imported")
		}
		if err != nil {
			return err
		}
		return printReport(w, rep, o.JSON, "imported into the working copy (nothing is published)")
	case "export":
		if o.Lab != "" {
			if o.Lesson != "" || o.Post != "" {
				return errors.New("name one document: --lesson, --post or --lab")
			}
			id, err := svc.LabAdmin.LabID(ctx, o.Lab)
			if err != nil {
				return fmt.Errorf("no lab has the slug %q", o.Lab)
			}
			out, err := pk.ExportLab(ctx, actor, id)
			if err != nil {
				return describe(err)
			}
			return writeOut(o.Out, out.JSON, w)
		}
		if o.Course != "" && o.Lesson == "" && o.Post == "" {
			return exportCourse(ctx, pk, actor, o, w)
		}
		typ, slug := "lesson", o.Lesson
		if o.Post != "" {
			typ, slug = "post", o.Post
		}
		if (o.Lesson == "") == (o.Post == "") {
			return errors.New("name one document: --lesson <slug>, --post <slug> or --lab <slug>")
		}
		id, err := pk.IDBySlug(ctx, typ, slug)
		if err != nil {
			return fmt.Errorf("no %s has the slug %q", typ, slug)
		}
		var names []string
		for _, n := range o.Sections {
			names = append(names, strings.TrimSpace(n))
		}
		out, err := pk.Export(ctx, actor, typ, id, names)
		if err != nil {
			return describe(err)
		}
		return writeOut(o.Out, out.JSON, w)
	default:
		if o.Course == "" {
			return errors.New("--course <slug> is required")
		}
		if o.Chapter < 0 {
			return errors.New("--chapter is the number of a chapter, from 1")
		}
		id, err := pk.IDBySlug(ctx, "course", o.Course)
		if err != nil {
			return fmt.Errorf("no course has the slug %q", o.Course)
		}
		ov, err := pk.Overview(ctx, actor, id, o.Chapter)
		if err != nil {
			return describe(err)
		}
		if !o.JSON {
			return writeOut(o.Out, []byte(ov.Markdown()), w)
		}
		raw, err := json.MarshalIndent(ov, "", "  ")
		if err != nil {
			return err
		}
		return writeOut(o.Out, raw, w)
	}
}

// readSource opens a package: a .ccpkg.zip bundle by its extension, else a json file ("-" is standard input).
func readSource(file string, in io.Reader) (packages.Source, func(), error) {
	if strings.HasSuffix(strings.ToLower(file), ".zip") {
		f, err := os.Open(file) //nolint:gosec // the administrator names their own file
		if err != nil {
			return packages.Source{}, func() {}, err
		}
		st, err := f.Stat()
		if err != nil {
			_ = f.Close()
			return packages.Source{}, func() {}, err
		}
		b, issues := packages.OpenBundle(f, st.Size())
		if len(issues) > 0 {
			_ = f.Close()
			return packages.Source{}, func() {}, describe(httpx.Validation(issues...))
		}
		return packages.Source{Bundle: b}, func() { _ = f.Close() }, nil
	}
	raw, err := readPackage(file, in)
	return packages.Source{Data: raw}, func() {}, err
}

func readPackage(file string, in io.Reader) ([]byte, error) {
	if file == "" {
		return nil, errors.New("name the package file (or - for standard input)")
	}
	if file == "-" {
		return io.ReadAll(io.LimitReader(in, packages.MaxDocumentBytes+1))
	}
	return os.ReadFile(file) //nolint:gosec // the administrator names their own file
}

func writeOut(path string, raw []byte, w io.Writer) error {
	if path == "" {
		_, err := w.Write(raw)
		return err
	}
	return os.WriteFile(path, raw, 0o644) //nolint:gosec // an export is meant to be shared
}

// describe turns a problem with issues into text a person can read and paste.
func describe(err error) error {
	var p *httpx.Problem
	if !errors.As(err, &p) || len(p.Issues) == 0 {
		return err
	}
	var b strings.Builder
	for _, is := range p.Issues {
		fmt.Fprintf(&b, "%s [%s]: %s\n", is.Path, is.Code, is.Message)
	}
	return errors.New(strings.TrimRight(b.String(), "\n"))
}

func printReport(w io.Writer, rep *packages.Report, asJSON bool, okText string) error {
	if asJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(rep); err != nil {
			return err
		}
	} else {
		for _, is := range rep.Issues {
			fmt.Fprintf(w, "%s [%s]: %s\n", is.Path, is.Code, is.Message)
		}
		if rep.MoreIssues > 0 {
			fmt.Fprintf(w, "... and %d more problems.\n", rep.MoreIssues)
		}
		for _, wn := range rep.Warnings {
			fmt.Fprintf(w, "warning %s [%s]: %s\n", wn.Path, wn.Code, wn.Message)
		}
		for _, b := range rep.BrokenBlocks { // kept as broken in the draft (D105): listed, never refused
			fmt.Fprintf(w, "broken %s block %d (%s) at %s:\n", b.Document, b.Index+1, b.Type, b.Path)
			for _, is := range b.Issues {
				fmt.Fprintf(w, "  %s [%s]: %s\n", is.Path, is.Code, is.Message)
			}
		}
		if rep.Valid {
			for _, d := range rep.Documents {
				fmt.Fprintf(w, "%s %s: %s\n", d.Type, d.Slug, okText)
			}
		}
	}
	if !rep.Valid {
		return errors.New("the package has problems")
	}
	return nil
}

// exportCourse writes a course as a .ccpkg.zip (its details, chapters, lessons, images and map), the
// same bundle the admin's Export makes; a zip is binary, so it needs --out.
func exportCourse(ctx context.Context, pk *packages.Service, actor uint64, o PackageOptions, w io.Writer) error {
	if o.Out == "" {
		return errors.New("a course export is a .ccpkg.zip: name the file with --out <file>.ccpkg.zip")
	}
	id, err := pk.IDBySlug(ctx, "course", o.Course)
	if err != nil {
		return fmt.Errorf("no course has the slug %q", o.Course)
	}
	f, err := os.Create(o.Out) //nolint:gosec // the administrator names their own file
	if err != nil {
		return err
	}
	sum, _, err := pk.ExportCourseZip(ctx, actor, f, id)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(o.Out)
		return describe(err)
	}
	_, err = fmt.Fprintf(w, "Wrote %s: %d lessons, %d images.\n", o.Out, sum.Documents, sum.Images)
	return err
}
