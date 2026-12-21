// Package importer loads the curriculum from the YAML content files (D87): domains and skills,
// courses with chapters, lessons, sections, architectures and maps, topics, careers and blog
// posts. The rules are D19: everything is
// validated before anything is written, sections are upserted by stable UUIDs, lessons and posts
// edited in the admin are skipped unless forced, and what leaves the files is archived, never
// deleted. Exercises, the assessment bank and labs are loaded by their own modules.
package importer

import (
	"fmt"
	"io/fs"
	"path"
	"sort"

	"cybercompass/internal/platform/jsonschema"
	"cybercompass/internal/platform/yamlx"
)

type domainsFile struct {
	Domains []struct {
		Slug        string `yaml:"slug"`
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
		Skills      []struct {
			Slug string `yaml:"slug"`
			Name string `yaml:"name"`
		} `yaml:"skills"`
	} `yaml:"domains"`
}

type topicsFile struct {
	Topics []topicFile `yaml:"topics"`
}

type topicFile struct {
	Slug     string   `yaml:"slug"`
	Domain   string   `yaml:"domain"`
	Level    int      `yaml:"level"`
	Title    string   `yaml:"title"`
	Summary  string   `yaml:"summary"`
	Lessons  []string `yaml:"lessons"`
	Requires []string `yaml:"requires"`
}

type careersFile struct {
	Careers []careerFile `yaml:"careers"`
}

type careerFile struct {
	Slug             string   `yaml:"slug"`
	Title            string   `yaml:"title"`
	Summary          string   `yaml:"summary"`
	Description      string   `yaml:"description"`
	Responsibilities []string `yaml:"responsibilities"`
	Domains          []struct {
		Domain string `yaml:"domain"`
		Level  int    `yaml:"level"`
	} `yaml:"domains"`
	Skills []string   `yaml:"skills"`
	Stages [][]string `yaml:"stages"`
}

type courseFile struct {
	Slug          string         `yaml:"slug"`
	Domain        string         `yaml:"domain"`
	Title         string         `yaml:"title"`
	Summary       string         `yaml:"summary"`
	Description   string         `yaml:"description"`
	Difficulty    int            `yaml:"difficulty"`
	PublishedAt   string         `yaml:"published_at"`
	Objectives    []string       `yaml:"objectives"`
	Skills        []string       `yaml:"skills"`
	Prerequisites []string       `yaml:"prerequisites"`
	Graph         map[string]any `yaml:"graph"`
	Chapters      []struct {
		Title   string       `yaml:"title"`
		Lessons []lessonFile `yaml:"lessons"`
	} `yaml:"chapters"`
}

type lessonFile struct {
	Slug         string        `yaml:"slug"`
	Title        string        `yaml:"title"`
	Summary      string        `yaml:"summary"`
	Minutes      int           `yaml:"minutes"`
	Objectives   []string      `yaml:"objectives"`
	Takeaways    []string      `yaml:"takeaways"`
	Resources    []resource    `yaml:"resources"`
	Architecture any           `yaml:"architecture"`
	Sections     []sectionFile `yaml:"sections"`
}

type resource struct {
	Label string `yaml:"label" json:"label"`
	URL   string `yaml:"url" json:"url"`
}

type sectionFile struct {
	Type    string `yaml:"type"`
	Heading any    `yaml:"heading"`
	// HeadingLevel is 1, 2 or 3 (D113); absent is 1.
	HeadingLevel any    `yaml:"heading_level"`
	Key          string `yaml:"key"`
	UUID         string `yaml:"uuid"`
	Payload      any    `yaml:"payload"`
	Sources      any    `yaml:"sources"`
}

type postFile struct {
	Slug        string        `yaml:"slug"`
	Title       string        `yaml:"title"`
	Summary     string        `yaml:"summary"`
	Tags        []string      `yaml:"tags"`
	PublishedAt string        `yaml:"published_at"`
	Cover       any           `yaml:"cover"`
	Sections    []sectionFile `yaml:"sections"`
}

// content is every curriculum file, read and checked against its schema.
type content struct {
	domains     domainsFile
	domainsFile yamlx.File
	topics      topicsFile
	topicsFile  yamlx.File
	careers     careersFile
	careersFile yamlx.File
	courses     []courseFile
	courseFiles []yamlx.File
	posts       []postFile
	postFiles   []yamlx.File
}

// read loads the files from the content tree. Every schema problem in every file is reported.
func read(fsys fs.FS, schemas *jsonschema.Set) (*content, error) {
	c := &content{}
	var problems yamlx.Problems
	collect := func(err error) error {
		if ps, ok := err.(yamlx.Problems); ok { //nolint:errorlint // Problems is returned unwrapped
			problems = append(problems, ps...)
			return nil
		}
		return err
	}
	var err error
	if c.domainsFile, err = yamlx.Read(fsys, "domains.yaml", schemas, "content/domains.schema.json", &c.domains); collect(err) != nil {
		return nil, err
	}
	if c.topicsFile, err = yamlx.Read(fsys, "topics.yaml", schemas, "content/topics.schema.json", &c.topics); collect(err) != nil {
		return nil, err
	}
	if c.careersFile, err = yamlx.Read(fsys, "careers.yaml", schemas, "content/careers.schema.json", &c.careers); collect(err) != nil {
		return nil, err
	}
	for _, dir := range []string{"courses", "posts"} {
		names, err := yamlNames(fsys, dir)
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			if dir == "courses" {
				var course courseFile
				f, err := yamlx.Read(fsys, name, schemas, "content/course.schema.json", &course)
				if collect(err) != nil {
					return nil, err
				}
				c.courses, c.courseFiles = append(c.courses, course), append(c.courseFiles, f)
			} else {
				var post postFile
				f, err := yamlx.Read(fsys, name, schemas, "content/post.schema.json", &post)
				if collect(err) != nil {
					return nil, err
				}
				c.posts, c.postFiles = append(c.posts, post), append(c.postFiles, f)
			}
		}
	}
	if len(problems) > 0 {
		return nil, problems
	}
	return c, nil
}

// yamlNames lists dir/*.yaml in name order (sorted by name).
func yamlNames(fsys fs.FS, dir string) ([]string, error) {
	names, err := fs.Glob(fsys, path.Join(dir, "*.yaml"))
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	return names, nil
}

// checkReferences is ContentSeeder::validate: topics name known domains, lessons and topics, topic
// prerequisites have no cycle, careers name known domains, skills and topics, and a topic's
// prerequisites sit in an earlier stage of every career that has it.
func (c *content) checkReferences() yamlx.Problems {
	var dp, tp, cp []problemAt
	var problems yamlx.Problems
	// A slug must not repeat within its list, so the lists must say so.
	seen := map[string]bool{}
	for i, d := range c.domains.Domains {
		dp = dupe(dp, seen, "domain "+d.Slug, fmt.Sprintf("domains.%d.slug", i))
		for j, s := range d.Skills {
			dp = dupe(dp, seen, "skill "+s.Slug, fmt.Sprintf("domains.%d.skills.%d.slug", i, j))
		}
	}
	for i, t := range c.topics.Topics {
		tp = dupe(tp, seen, "topic "+t.Slug, fmt.Sprintf("topics.%d.slug", i))
	}
	for i, career := range c.careers.Careers {
		cp = dupe(cp, seen, "career "+career.Slug, fmt.Sprintf("careers.%d.slug", i))
	}
	for i, course := range c.courses {
		if seen["course "+course.Slug] {
			problems = append(problems, locate(c.courseFiles[i], []problemAt{{"slug", "duplicate_slug", "Another course file has this slug."}})...)
		}
		seen["course "+course.Slug] = true
	}
	domains, skills := map[string]bool{}, map[string]bool{}
	for _, d := range c.domains.Domains {
		domains[d.Slug] = true
		for _, s := range d.Skills {
			skills[s.Slug] = true
		}
	}
	lessons := map[string]bool{}
	for _, course := range c.courses {
		for _, ch := range course.Chapters {
			for _, l := range ch.Lessons {
				lessons[l.Slug] = true
			}
		}
	}
	topics := map[string]topicFile{}
	for _, t := range c.topics.Topics {
		topics[t.Slug] = t
	}
	for i, t := range c.topics.Topics {
		if !domains[t.Domain] {
			tp = append(tp, problemAt{fmt.Sprintf("topics.%d.domain", i), "unknown_domain", "Unknown domain " + t.Domain + "."})
		}
		for j, l := range t.Lessons {
			if !lessons[l] {
				tp = append(tp, problemAt{fmt.Sprintf("topics.%d.lessons.%d", i, j), "unknown_lesson", "Unknown lesson " + l + "."})
			}
		}
		for j, r := range t.Requires {
			if _, ok := topics[r]; !ok {
				tp = append(tp, problemAt{fmt.Sprintf("topics.%d.requires.%d", i, j), "unknown_topic", "Unknown prerequisite " + r + "."})
			}
		}
	}
	if cycle := findCycle(c.topics.Topics, topics); cycle != nil {
		tp = append(tp, problemAt{"topics", "cycle", "Topic prerequisites form a cycle: " + joinArrow(cycle) + "."})
	}
	for i, career := range c.careers.Careers {
		for j, d := range career.Domains {
			if !domains[d.Domain] {
				cp = append(cp, problemAt{fmt.Sprintf("careers.%d.domains.%d.domain", i, j), "unknown_domain", "Unknown domain " + d.Domain + "."})
			}
		}
		for j, s := range career.Skills {
			if !skills[s] {
				cp = append(cp, problemAt{fmt.Sprintf("careers.%d.skills.%d", i, j), "unknown_skill", "Unknown skill " + s + "."})
			}
		}
		stageOf := map[string]int{}
		var order []string
		for si, stage := range career.Stages {
			for ti, t := range stage {
				if _, ok := topics[t]; !ok {
					cp = append(cp, problemAt{fmt.Sprintf("careers.%d.stages.%d.%d", i, si, ti), "unknown_topic", "Unknown topic " + t + "."})
					continue
				}
				if _, seen := stageOf[t]; !seen {
					order = append(order, t)
				}
				stageOf[t] = si
			}
		}
		for _, t := range order {
			for _, req := range topics[t].Requires {
				if s, ok := stageOf[req]; !ok || s >= stageOf[t] {
					cp = append(cp, problemAt{fmt.Sprintf("careers.%d.stages", i), "stage_order", fmt.Sprintf("Topic %s needs %s in an earlier stage.", t, req)})
				}
			}
		}
	}
	problems = append(problems, locate(c.domainsFile, dp)...)
	return append(append(problems, locate(c.topicsFile, tp)...), locate(c.careersFile, cp)...)
}

// dupe adds a problem when key was seen before.
func dupe(list []problemAt, seen map[string]bool, key, path string) []problemAt {
	if seen[key] {
		list = append(list, problemAt{path, "duplicate_slug", "This slug is used twice."})
	}
	seen[key] = true
	return list
}

type problemAt struct{ path, code, message string }

func locate(f yamlx.File, list []problemAt) yamlx.Problems {
	out := make(yamlx.Problems, len(list))
	for i, p := range list {
		line, col, _ := yamlx.Locate(f.Data, f.Value, p.path)
		out[i] = yamlx.Problem{File: f.Name, Line: line, Col: col, Path: p.path, Code: p.code, Message: p.message}
	}
	return out
}

// findCycle returns a prerequisite cycle (first topic repeated at the end), or nil.
func findCycle(list []topicFile, topics map[string]topicFile) []string {
	state := map[string]string{}
	var path []string
	var visit func(t string) []string
	visit = func(t string) []string {
		switch state[t] {
		case "done":
			return nil
		case "active":
			for i, p := range path {
				if p == t {
					return append(append([]string{}, path[i:]...), t)
				}
			}
		}
		state[t] = "active"
		path = append(path, t)
		for _, req := range topics[t].Requires {
			if _, ok := topics[req]; ok {
				if cycle := visit(req); cycle != nil {
					return cycle
				}
			}
		}
		path = path[:len(path)-1]
		state[t] = "done"
		return nil
	}
	for _, t := range list {
		if cycle := visit(t.Slug); cycle != nil {
			return cycle
		}
	}
	return nil
}

func joinArrow(list []string) string {
	out := ""
	for i, s := range list {
		if i > 0 {
			out += " -> "
		}
		out += s
	}
	return out
}
