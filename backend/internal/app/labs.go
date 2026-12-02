package app

import (
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"

	"cybercompass/internal/labs"
	"cybercompass/internal/platform/yamlx"
)

// CheckLabs validates every lab file of dir (labs/*.yaml) and replays its reference solutions and
// decoys through the engines (D76, D78): every solution must complete the lab and no decoy may. It
// prints one line per lab and returns an error naming how many failed.
func CheckLabs(dir fs.FS, w io.Writer) error {
	files, err := fs.Glob(dir, "labs/*.yaml")
	if err != nil {
		return err
	}
	sort.Strings(files)
	v := labs.NewValidator(labs.Default())
	failed := 0
	for _, f := range files {
		raw, err := fs.ReadFile(dir, f)
		if err != nil {
			return err
		}
		data, err := yamlx.Generic(raw)
		m, ok := data.(map[string]any)
		if err != nil || !ok {
			fmt.Fprintf(w, "FAIL %s: not a YAML object\n", path.Base(f))
			failed++
			continue
		}
		report := v.Check(labs.FromContent(m), true)
		if report.OK() {
			fmt.Fprintf(w, "ok   %s\n", path.Base(f))
			continue
		}
		failed++
		fmt.Fprintf(w, "FAIL %s\n  %s\n", path.Base(f), strings.Join(report.Messages(), "\n  "))
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d labs failed", failed, len(files))
	}
	return nil
}
