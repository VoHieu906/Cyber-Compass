package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"cybercompass/internal/assessment"
	"cybercompass/internal/content"
	"cybercompass/internal/labs"
	"cybercompass/internal/learning"
	"cybercompass/internal/platform/config"
)

// Content builds the content module over the app's database and uploads disk.
func (a *App) Content(ctx context.Context) (*content.Service, error) {
	disk, err := a.Disk(ctx)
	if err != nil {
		return nil, err
	}
	return content.New(a.DB, a.Config.ContentScripted3D, disk), nil
}

// ImportContent loads every content file in this order: the
// curriculum (domains, courses, topics, careers, posts), then the exercises that point at its
// sections, then the assessment bank. Labs join in F8 Phase 8. Each step is one transaction and
// writes nothing when its files have a problem. force overwrites what was edited in the admin.
func (a *App) ImportContent(ctx context.Context, fsys fs.FS, force bool, w io.Writer) error {
	svc, err := a.Content(ctx)
	if err != nil {
		return err
	}
	report, err := svc.Import(ctx, fsys, force)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "Content: %d domains, %d courses (%d lessons written), %d topics, %d careers, %d posts (%d written).\n",
		report.Domains, report.Courses, report.LessonsWritten, report.Topics, report.Careers, report.Posts, report.PostsWritten)
	if report.MediaRestored > 0 {
		fmt.Fprintf(w, "Images restored (the row existed but its file was missing): %d.\n", report.MediaRestored)
	}
	if len(report.Skipped) > 0 {
		fmt.Fprintln(w, "Skipped (edited in the admin; use content:import --force to overwrite): "+strings.Join(report.Skipped, ", "))
	}
	if len(report.Archived) > 0 {
		fmt.Fprintln(w, "Archived (no longer in the content files): "+strings.Join(report.Archived, ", "))
	}
	if len(report.CoursesSkipped) > 0 {
		fmt.Fprintln(w, "Course metadata skipped (written in the admin; use content:import --force to overwrite): "+strings.Join(report.CoursesSkipped, ", "))
	}
	if len(report.GraphsSkipped) > 0 {
		fmt.Fprintln(w, "Course maps skipped (saved in the admin; use content:import --force to overwrite): "+strings.Join(report.GraphsSkipped, ", "))
	}
	for _, warning := range report.Warnings {
		fmt.Fprintln(w, "Course map: "+warning)
	}

	schemas := svc.Blocks().Schemas()
	exercises, err := learning.NewExerciseLoader(a.DB, schemas, content.LessonSectionUUID).Load(ctx, fsys)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "Exercises: %d lessons, %d questions.\n", exercises.Exercises, exercises.Questions)
	if len(exercises.Archived) > 0 {
		fmt.Fprintln(w, "Archived (no longer in the exercise files): "+strings.Join(exercises.Archived, ", "))
	}

	bank, err := assessment.NewBankLoader(a.DB, schemas).Load(ctx, fsys)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "Assessment: %s, %d questions.\n", bank.Assessment, bank.Questions)
	if len(bank.Archived) > 0 {
		fmt.Fprintln(w, "Archived (no longer in the assessment file): "+strings.Join(bank.Archived, ", "))
	}

	labReport, err := labs.NewLoader(a.DB).Load(ctx, fsys, force)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "Labs: %d written.\n", labReport.Labs)
	if len(labReport.Skipped) > 0 {
		fmt.Fprintln(w, "Skipped (edited in the admin; use content:import --force to overwrite): "+strings.Join(labReport.Skipped, ", "))
	}
	if len(labReport.Archived) > 0 {
		fmt.Fprintln(w, "Archived (no longer in the lab files): "+strings.Join(labReport.Archived, ", "))
	}
	return nil
}

// ImportLabs loads only the lab files (content:import-labs).
func (a *App) ImportLabs(ctx context.Context, fsys fs.FS, force bool, w io.Writer) error {
	r, err := labs.NewLoader(a.DB).Load(ctx, fsys, force)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "Labs: %d written, %d skipped, %d archived.\n", r.Labs, len(r.Skipped), len(r.Archived))
	return nil
}

// E2ECourseMap installs or removes the test course map on Applied Cryptography (the Playwright
// suite's fixture). It refuses to run outside local and testing environments.
func (a *App) E2ECourseMap(ctx context.Context, action string, w io.Writer) error {
	if a.Config.Env != config.EnvLocal && a.Config.Env != config.EnvTesting {
		return errors.New("cybercompass:e2e-course-map runs only in local and testing environments")
	}
	svc, err := a.Content(ctx)
	if err != nil {
		return err
	}
	done, err := svc.E2ECourseMap(ctx, action)
	if err != nil {
		return err
	}
	return json.NewEncoder(w).Encode(map[string]string{done: content.E2ECourse})
}
