package app

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"cybercompass/internal/content/packages"
	"cybercompass/internal/labs"
)

// RenderGuides generates the two AI authoring guides from their sources in src (the content-format
// folder), the block registry and the lab engines (ARCHITECTURE §6.10): file name to text.
func (a *App) RenderGuides(src fs.FS) (map[string]string, error) {
	svc, err := a.Services()
	if err != nil {
		return nil, err
	}
	lessons, err := svc.Packages.RenderGuide(src)
	if err != nil {
		return nil, err
	}
	g, err := svc.LabAdmin.Guide()
	if err != nil {
		return nil, err
	}
	lab, err := packages.RenderLabGuide(src, labGuideData(g))
	if err != nil {
		return nil, err
	}
	return map[string]string{packages.GuideFileName: lessons, packages.LabGuideName: lab}, nil
}

func labGuideData(g labs.Guide) packages.LabGuideData {
	d := packages.LabGuideData{MaxListed: g.MaxListed, MaxActions: g.MaxActions, MaxAnswerLength: g.MaxAnswerLength, MaxStateKB: g.MaxStateKB, PerMin: g.PerMin,
		MaxCheckpoints: g.MaxCheckpoints, TitleMax: g.TitleMax, SummaryMax: g.SummaryMax, MinutesMin: g.MinutesMin, MinutesMax: g.MinutesMax, Limits: g.Limits}
	for _, e := range g.Engines {
		d.Engines = append(d.Engines, packages.EngineDoc{Key: e.Key, Description: e.Description, CheckpointKinds: e.CheckpointKinds, CanConclude: e.CanConclude, Schema: e.Schema, Starter: e.Starter, Example: e.Example})
	}
	return d
}

// FormatGuides is `content:format-guide`: it writes both guides next to their sources in dir (or,
// with check, only reports the ones that are out of date and fails).
func (a *App) FormatGuides(_ context.Context, dir string, check bool, w io.Writer) error {
	guides, err := a.RenderGuides(os.DirFS(dir))
	if err != nil {
		return err
	}
	names := make([]string, 0, len(guides))
	for n := range guides {
		names = append(names, n)
	}
	sort.Strings(names)
	var stale []string
	for _, n := range names {
		path := filepath.Join(dir, n)
		if check {
			if have, err := os.ReadFile(path); err != nil || string(have) != guides[n] { //nolint:gosec // the administrator names the folder
				stale = append(stale, n)
			}
			continue
		}
		if err := os.WriteFile(path, []byte(guides[n]), 0o644); err != nil { //nolint:gosec // the guides are meant to be shared
			return fmt.Errorf("write %s: %w", path, err)
		}
		fmt.Fprintf(w, "Wrote %s.\n", path)
	}
	if len(stale) > 0 {
		return fmt.Errorf("%s out of date: run content:format-guide", strings.Join(stale, " and "))
	}
	if check {
		fmt.Fprintln(w, "The AI authoring guides are current.")
	}
	return nil
}
