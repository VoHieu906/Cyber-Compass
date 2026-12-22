package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"

	"cybercompass/internal/content/authoring"
)

// ApplyHeadingLevels gives admin-owned lessons the heading levels of the content files, which
// content:import skips (ARCHITECTURE §6.7). Every line starts with the lesson's slug, so a job's log
// reads well whatever order it is shown in. What could not be matched is reported, never an error.
func (a *App) ApplyHeadingLevels(ctx context.Context, fsys fs.FS, as string, dryRun bool, w io.Writer) error {
	if as == "" {
		return errors.New("--as <admin email> is required: the new revisions are recorded for that administrator")
	}
	svc, err := a.Services()
	if err != nil {
		return err
	}
	actor, err := svc.Auth.ActiveAdminID(ctx, as)
	if err != nil {
		return fmt.Errorf("%s is not an active admin", as)
	}
	outlines, err := svc.Content.Outlines(fsys)
	if err != nil {
		return err
	}
	set, lessons, skipped, alone := 0, 0, 0, 0
	for _, o := range outlines {
		want := make([]authoring.OutlineHeading, len(o.Headings))
		for i, h := range o.Headings {
			want[i] = authoring.OutlineHeading(h)
		}
		r, err := svc.Authoring.ApplyLevels(ctx, actor, o.Slug, want, dryRun)
		if err != nil {
			return fmt.Errorf("%s: %w (the lessons before it are done; run this again)", o.Slug, describe(err))
		}
		skipped += len(r.Skipped)
		for _, s := range r.Skipped {
			fmt.Fprintf(w, "%s  SKIPPED  %q: %s\n", o.Slug, s.Text, s.Reason)
		}
		switch {
		case r.LeftAlone != "":
			alone++
			fmt.Fprintf(w, "%s  LESSON SKIPPED, nothing written (%d headings to set): %s\n", o.Slug, len(r.Set), r.LeftAlone)
		case len(r.Set) == 0:
			fmt.Fprintf(w, "%s  nothing to set\n", o.Slug)
		default:
			for _, s := range r.Set {
				fmt.Fprintf(w, "%s  level %d  %q\n", o.Slug, s.Level, s.Text)
			}
			verb := "published as"
			if dryRun {
				verb = "would publish"
			}
			fmt.Fprintf(w, "%s  %d headings, %s revision %d\n", o.Slug, len(r.Set), verb, r.Version)
			set, lessons = set+len(r.Set), lessons+1
		}
	}
	lead := "Done"
	if dryRun {
		lead = "Dry run, nothing changed"
	}
	fmt.Fprintf(w, "%s: %d headings in %d lessons; %d headings skipped; %d lessons skipped; %d lessons looked at.\n", lead, set, lessons, skipped, alone, len(outlines))
	return nil
}
