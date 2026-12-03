package packages

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"unicode/utf8"

	"cybercompass/internal/content/documents"
	"cybercompass/internal/platform/httpx"
)

// The limits of a zip bundle (ARCHITECTURE §6.10; the AI guides' "Limits" tables say the same).
const (
	MaxBundleBytes   = 250 << 20 // the uploaded file, compressed
	MaxUnpackedBytes = 1 << 30   // every entry together, as the zip declares them
	MaxEntries       = 5000
	MaxRatio         = 100      // uncompressed over compressed, for an entry over 1 MB
	MaxTextBytes     = 1 << 20  // one `$file` text
	MaxFileDepth     = 3        // `$file` json files that name `$file`s
	MaxResolvedBytes = 32 << 20 // every `$file` of one manifest together, each reference counted
	ratioFloor       = 1 << 20
	maxImageBytes    = 5 << 20 // authoring.MediaMaxBytes; reading stops one byte past it
)

// TextExtensions are the files a bundle may hold besides images (a `$file` is one of them).
var TextExtensions = []string{"md", "txt", "json", "html", "css", "js", "ts", "tsx", "py", "sh", "ps1", "php", "go", "rs", "c", "h", "java", "sql", "yaml", "yml", "toml", "ini", "conf", "log", "csv", "xml"}

// ImageExtensions are the images a bundle may hold (stored as WebP, ARCHITECTURE §6.7 "Media").
var ImageExtensions = []string{"png", "jpg", "jpeg", "webp"}

var archiveExtensions = []string{"zip", "tar", "gz", "tgz", "bz2", "xz", "7z", "rar", "jar", "war", "apk", "iso"}

// Bundle is an opened `.ccpkg.zip`: `manifest.json` at its root, `{"$file": ...}` references to
// text and json entries, and images under any folder. Nothing is unpacked to disk: an entry is read
// when a reference names it, never past the size the zip declares for it.
type Bundle struct {
	files map[string]*zip.File
	names []string // sorted

	over     bool // the budget was exceeded and said so once
	resolved int  // bytes of every `$file` read so far, against MaxResolvedBytes
}

func entryIssue(entry, code, lead, expected, found string, example any) httpx.Issue {
	return documents.Mismatch("zip."+label(entry), code, lead, expected, found, example)
}

// label makes an entry name safe to put in an issue path: no dots splitting the path, at most 80 characters.
func label(name string) string {
	b := make([]rune, 0, len(name))
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '/':
			b = append(b, r)
		case len(b) > 0 && b[len(b)-1] != '_':
			b = append(b, '_')
		}
	}
	if len(b) > 80 {
		b = b[:80]
	}
	return string(b)
}

func safeName(name string) bool {
	if name == "" || strings.ContainsAny(name, "\x00\\") || strings.HasPrefix(name, "/") || (len(name) > 1 && name[1] == ':') {
		return false
	}
	for _, p := range strings.Split(name, "/") {
		if p == ".." || p == "." || p == "" {
			return false
		}
	}
	return true
}

func extOf(name string) string { return strings.ToLower(strings.TrimPrefix(path.Ext(name), ".")) }

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// declaredEntries is the entry count the zip's end record announces (0xFFFF, the zip64 marker, when it
// does not fit), read before the directory itself is parsed so a flood of records is never loaded.
func declaredEntries(r io.ReaderAt, size int64) int {
	n := min(size, 22+0xFFFF)
	buf := make([]byte, n)
	if _, err := r.ReadAt(buf, size-n); err != nil && !errors.Is(err, io.EOF) {
		return 0
	}
	for i := len(buf) - 22; i >= 0; i-- {
		if buf[i] == 'P' && buf[i+1] == 'K' && buf[i+2] == 5 && buf[i+3] == 6 {
			return int(binary.LittleEndian.Uint16(buf[i+10:]))
		}
	}
	return 0
}

// OpenBundle reads the zip's directory and checks every entry against the limits before anything
// is read: the count, names that stay inside the package, no nested archive, allowed file types,
// the compression ratio, the unpacked total and that there is a manifest. Every problem is reported.
func OpenBundle(r io.ReaderAt, size int64) (*Bundle, []httpx.Issue) {
	if size > MaxBundleBytes {
		return nil, []httpx.Issue{documents.Mismatch("package", "max_size", "The bundle is too large.", fmt.Sprintf("at most %d MB", MaxBundleBytes>>20), fmt.Sprintf("%.1f MB", float64(size)/(1<<20)), nil)}
	}
	if n := declaredEntries(r, size); n > MaxEntries {
		return nil, []httpx.Issue{documents.Mismatch("package", "max_entries", "The zip has too many entries.", fmt.Sprintf("at most %d entries", MaxEntries), fmt.Sprintf("%d entries", n), nil)}
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, []httpx.Issue{documents.Mismatch("package", "not_a_zip", "", "a valid .zip archive", "a file that is not one ("+err.Error()+")", nil)}
	}
	if len(zr.File) > MaxEntries {
		return nil, []httpx.Issue{documents.Mismatch("package", "max_entries", "The zip has too many entries.", fmt.Sprintf("at most %d entries", MaxEntries), fmt.Sprintf("%d entries", len(zr.File)), nil)}
	}
	b := &Bundle{files: map[string]*zip.File{}}
	var issues []httpx.Issue
	var total uint64
	for _, f := range zr.File {
		name := f.Name
		if strings.HasSuffix(name, "/") {
			continue // a folder
		}
		if !safeName(name) {
			issues = append(issues, entryIssue(name, "entry_path", "An entry's path must stay inside the package.",
				"a relative path with forward slashes and no `..`, no leading `/`, no drive letter", documents.Describe(name), "media/diagram.png"))
			continue
		}
		if _, dup := b.files[name]; dup {
			issues = append(issues, entryIssue(name, "duplicate_entry", "", "each path once in the zip", documents.Describe(name)+" twice", nil))
			continue
		}
		ext := extOf(name)
		switch {
		case !f.Mode().IsRegular():
			issues = append(issues, entryIssue(name, "entry_type", "", "regular files only", documents.Describe(name)+" is a link or a special file", nil))
			continue
		case has(archiveExtensions, ext):
			issues = append(issues, entryIssue(name, "nested_archive", "A bundle cannot hold another archive.", "text files and images only", documents.Describe(name)+fmt.Sprintf(" (a .%s archive)", ext), nil))
			continue
		case !has(TextExtensions, ext) && !has(ImageExtensions, ext):
			issues = append(issues, entryIssue(name, "file_type", "", "a file of type: "+strings.Join(append(append([]string{}, TextExtensions...), ImageExtensions...), ", "), documents.Describe(name)+fmt.Sprintf(" (.%s)", ext), nil))
			continue
		case f.UncompressedSize64 > ratioFloor && f.CompressedSize64 > 0 && f.UncompressedSize64/f.CompressedSize64 > MaxRatio:
			issues = append(issues, entryIssue(name, "zip_bomb", "This entry compresses suspiciously well.", fmt.Sprintf("a compression ratio of at most %d to 1", MaxRatio),
				fmt.Sprintf("%d to 1", f.UncompressedSize64/f.CompressedSize64), nil))
			continue
		}
		total += f.UncompressedSize64
		b.files[name] = f
		b.names = append(b.names, name)
	}
	if total > MaxUnpackedBytes {
		issues = append(issues, documents.Mismatch("package", "max_unpacked", "The unpacked bundle would be too large.", fmt.Sprintf("at most %d MB unpacked", MaxUnpackedBytes>>20), fmt.Sprintf("%d MB", total>>20), nil))
	}
	if _, ok := b.files["manifest.json"]; !ok && len(issues) == 0 {
		issues = append(issues, documents.Mismatch("package", "no_manifest", "A zip bundle needs its package document at the root.", "a file named manifest.json at the root of the zip", "entries: "+b.sample(), nil))
	}
	sort.Strings(b.names)
	if len(issues) > 0 {
		return nil, issues
	}
	return b, nil
}

func (b *Bundle) sample() string {
	names := append([]string{}, b.names...)
	sort.Strings(names)
	if len(names) > 8 {
		names = append(names[:8], fmt.Sprintf("... %d more", len(b.names)-8))
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// read returns an entry's bytes; more than `max` bytes, or more than the zip declares, is an error text.
func (b *Bundle) read(name string, max int64) (data []byte, problem string) {
	f, ok := b.files[name]
	if !ok {
		return nil, "missing"
	}
	if f.UncompressedSize64 > uint64(max) { //nolint:gosec // a positive limit
		return nil, fmt.Sprintf("%d bytes", f.UncompressedSize64)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, "unreadable: " + err.Error()
	}
	defer func() { _ = rc.Close() }()
	data, err = io.ReadAll(io.LimitReader(rc, int64(min(f.UncompressedSize64, uint64(max)))+1)) //nolint:gosec // bounded by the limit
	switch {
	case err != nil:
		return nil, "unreadable: " + err.Error()
	case uint64(len(data)) > f.UncompressedSize64:
		return nil, "larger than the zip says it is"
	}
	return data, ""
}

// Image returns an image entry's bytes (at most 5 MB). ok is false when the zip has no such image;
// the problem says what is wrong with an entry that exists but cannot be read.
func (b *Bundle) Image(name string) (data []byte, problem string) {
	if !safeName(name) || !has(ImageExtensions, extOf(name)) {
		return nil, "missing"
	}
	return b.read(name, maxImageBytes)
}

// ImageNames lists the images the zip holds.
func (b *Bundle) ImageNames() []string {
	var out []string
	for _, n := range b.names {
		if has(ImageExtensions, extOf(n)) {
			out = append(out, n)
		}
	}
	return out
}

// Manifest reads manifest.json and replaces every `{"$file": "path"}` with that entry: a `.json`
// entry is parsed (and may use `$file` again, three levels deep), any other is its UTF-8 text with
// the BOM removed and line breaks as \n. Problems are issues at the place of the reference.
func (b *Bundle) Manifest() (any, []httpx.Issue) {
	data, problem := b.read("manifest.json", MaxDocumentBytes)
	if problem != "" {
		return nil, []httpx.Issue{documents.Mismatch("manifest.json", "max_size", "The package document is too large.", fmt.Sprintf("at most %d MB", MaxDocumentBytes>>20), problem, nil)}
	}
	root, issues := parse(data)
	if len(issues) > 0 {
		for i := range issues {
			issues[i].Message = "manifest.json: " + issues[i].Message
		}
		return nil, issues
	}
	var found []httpx.Issue
	return b.resolve(root, "", 0, &found), found
}

func (b *Bundle) resolve(node any, at string, level int, issues *[]httpx.Issue) any {
	switch x := node.(type) {
	case []any:
		out := make([]any, len(x))
		for i, c := range x {
			out[i] = b.resolve(c, join(at, fmt.Sprint(i)), level, issues)
		}
		return out
	case map[string]any:
		if ref, ok := x["$file"]; ok {
			if len(x) != 1 {
				*issues = append(*issues, documents.Mismatch(orPackage(at), "file_reference", `A "$file" reference stands alone.`, `{"$file": "path/in/the/zip"} with no other field`, "an object with: "+strings.Join(sortedKeys(x), ", "), nil))
				return nil
			}
			return b.file(ref, at, level, issues)
		}
		out := make(map[string]any, len(x))
		for k, c := range x {
			out[k] = b.resolve(c, join(at, k), level, issues)
		}
		return out
	}
	return node
}

func (b *Bundle) file(ref any, at string, level int, issues *[]httpx.Issue) any {
	name, ok := ref.(string)
	if len(*issues) > 2*MaxIssues || b.resolved > MaxResolvedBytes {
		if b.resolved > MaxResolvedBytes && !b.over {
			b.over = true
			*issues = append(*issues, documents.Mismatch(orPackage(at), "file_budget", "The `$file` references together are too large.",
				fmt.Sprintf("the files named by `$file` add up to at most %d MB, each reference counted", MaxResolvedBytes>>20), "more than that; name a file once and refer to it by its id or key where you can", nil))
		}
		return nil
	}
	fail := func(code, lead, expected, found string) any {
		*issues = append(*issues, documents.Mismatch(orPackage(at), code, lead, expected, found, nil))
		return nil
	}
	switch {
	case !ok || !safeName(name):
		return fail("file_path", `A "$file" names a file inside the zip.`, "a relative path such as lessons/arp.json", documents.Describe(ref))
	case b.files[name] == nil:
		return fail("file_missing", `A "$file" names a file the zip does not hold.`, "a path of the zip: "+b.sample(), documents.Describe(name))
	}
	if extOf(name) == "json" {
		if level >= MaxFileDepth {
			return fail("file_depth", "", fmt.Sprintf("json files that name other files at most %d levels deep", MaxFileDepth), documents.Describe(name)+" is one level deeper")
		}
		data, problem := b.read(name, MaxDocumentBytes)
		if problem != "" {
			return fail("file_size", "", fmt.Sprintf("a json file of at most %d MB", MaxDocumentBytes>>20), documents.Describe(name)+": "+problem)
		}
		b.resolved += len(data)
		v, found := parse(data)
		if len(found) > 0 {
			for _, is := range found {
				is.Path = orPackage(at)
				is.Message = fmt.Sprintf("In %s: %s", documents.Describe(name), is.Message)
				*issues = append(*issues, is)
			}
			return nil
		}
		return b.resolve(v, at, level+1, issues)
	}
	if has(ImageExtensions, extOf(name)) {
		return fail("file_type", `A "$file" is a text or json file; an image is named {"file": ..., "alt": ...} in a media block.`, "a text or json file", documents.Describe(name)+" (an image)")
	}
	data, problem := b.read(name, MaxTextBytes)
	if problem != "" {
		return fail("file_size", "", fmt.Sprintf("a text file of at most %d MB", MaxTextBytes>>20), documents.Describe(name)+": "+problem)
	}
	b.resolved += len(data)
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		return fail("file_encoding", "", "UTF-8 text", documents.Describe(name)+" is not valid UTF-8")
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}
