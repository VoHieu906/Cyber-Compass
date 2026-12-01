package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"cybercompass/internal/content/documents"
	"cybercompass/internal/content/store"
)

// E2ECourse is the course the test map is installed on.
const E2ECourse = "applied-cryptography"

type obj = map[string]any

// e2eFixture is a small test course map on Applied Cryptography for the Playwright suite and
// browser checks (F3). It is a fixture, not seed content. Sections are named by key and turned
// into this database's section UUIDs when it is used.
func e2eFixture() (graph obj, architectures map[string]obj) {
	graph = obj{
		"version": 1, "problem": "Keep data secret and unaltered, at rest and on the way, from people who should not read or change it.",
		"layout": "auto",
		"edges": []any{
			obj{"from": "hashing-and-passwords", "to": "symmetric-asymmetric-encryption", "type": "contrasts-with", "label": "one-way or keyed"},
			obj{"from": "symmetric-asymmetric-encryption", "to": "tls-overview", "type": "feeds-into"},
		},
	}
	architectures = map[string]obj{
		"hashing-and-passwords": {
			"version": 1, "problem": "Store passwords so that a stolen database does not give them away.", "shape": "pipeline",
			"nodes": []any{
				obj{"id": "password", "label": "Password typed at sign-up", "section": "what-a-hash-does", "note": "The only moment the plain password exists on the server."},
				obj{"id": "salt", "label": "Unique salt", "section": "passwords-need-slow-hashes", "note": "Random per user, so equal passwords give different digests."},
				obj{"id": "slow", "label": "Slow hash (Argon2, bcrypt)", "section": "passwords-need-slow-hashes", "note": "Deliberately expensive, so guessing at scale is too slow to pay off."},
				obj{"id": "digest", "label": "Stored digest", "section": "hashing-is-not-encryption", "note": "One-way: there is no key that turns it back into the password.", "lesson": "symmetric-asymmetric-encryption"},
			},
			"edges": []any{},
		},
		"symmetric-asymmetric-encryption": {
			"version": 1, "problem": "Share secrets with someone you have never met, quickly enough to use every day.", "shape": "matrix",
			"rows": []any{"Keys", "Speed", "Best for"}, "cols": []any{"Symmetric", "Asymmetric"},
			"nodes": []any{
				obj{"id": "sym-keys", "label": "One shared key", "cell": []any{0, 0}, "section": "symmetric-one-shared-key"},
				obj{"id": "asym-keys", "label": "Public and private key pair", "cell": []any{0, 1}, "section": "asymmetric-a-key-pair"},
				obj{"id": "sym-speed", "label": "Fast, for bulk data", "cell": []any{1, 0}},
				obj{"id": "asym-speed", "label": "Slow, for small data", "cell": []any{1, 1}},
				obj{"id": "sym-use", "label": "Encrypting the session", "cell": []any{2, 0}, "lesson": "tls-overview"},
				obj{"id": "asym-use", "label": "Agreeing keys and signing", "cell": []any{2, 1}, "section": "signatures"},
			},
			"edges": []any{},
		},
		"tls-overview": {
			"version": 1, "problem": "Talk privately to the right server over a network anyone can watch.", "shape": "layers",
			"nodes": []any{
				obj{"id": "app", "label": "HTTP: the page you asked for"},
				obj{"id": "record", "label": "TLS record: encrypted and authenticated", "section": "the-tls-13-handshake-simplified"},
				obj{"id": "trust", "label": "Certificate chain: who the server is", "section": "certificates-and-trust"},
				obj{"id": "tcp", "label": "TCP: reliable delivery"},
			},
			"edges": []any{},
		},
	}
	return graph, architectures
}

// roundTrip makes a value comparable with what the database returns (numbers become float64).
func roundTrip(v any) (any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out any
	return out, json.Unmarshal(raw, &out)
}

// E2ECourseMap installs or removes the test course map. `install` writes it only where nothing
// exists yet and `remove` deletes only what equals the fixture, so a real map is never touched. The
// caller (the command) has already refused environments other than local and testing.
func (s *Service) E2ECourseMap(ctx context.Context, action string) (string, error) {
	if action != "install" && action != "remove" {
		return "", errors.New("the action is install or remove")
	}
	q := store.New(s.db)
	courseID, err := q.CourseIDBySlug(ctx, E2ECourse)
	if err != nil {
		return "", fmt.Errorf("course %s: %w", E2ECourse, err)
	}
	graph, archs := e2eFixture()
	lessonIDs := map[string]uint64{}
	slugs := make([]string, 0, len(archs))
	for slug := range archs {
		slugs = append(slugs, slug)
	}
	rows, err := q.LessonsBySlugs(ctx, slugs)
	if err != nil {
		return "", err
	}
	for _, r := range rows {
		lessonIDs[r.Slug] = r.ID
	}
	// Section keys become this database's section UUIDs, and each architecture is validated.
	resolved := map[string]obj{}
	for slug, arch := range archs {
		id, ok := lessonIDs[slug]
		if !ok {
			return "", fmt.Errorf("lesson %s is not in the database", slug)
		}
		for _, n := range arch["nodes"].([]any) {
			if node := n.(obj); node["section"] != nil {
				node["section"] = documents.LessonSectionUUID(slug, node["section"].(string))
			}
		}
		uuids, err := q.LessonSectionUUIDsOf(ctx, id)
		if err != nil {
			return "", err
		}
		clean, issues, err := s.maps.Architecture(arch, uuids, slug)
		if err != nil {
			return "", err
		}
		if len(issues) > 0 {
			return "", fmt.Errorf("the test course map no longer fits the lessons: %v", issues)
		}
		resolved[slug] = clean
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback() //nolint:errcheck // no effect after Commit
	tq := q.WithTx(tx)
	if action == "install" {
		if _, err := tq.CourseGraph(ctx, courseID); errors.Is(err, sql.ErrNoRows) {
			raw, _ := json.Marshal(graph)
			if err := tq.UpsertCourseGraph(ctx, store.UpsertCourseGraphParams{CourseID: courseID, Graph: raw, LockVersion: 1}); err != nil {
				return "", err
			}
		} else if err != nil {
			return "", err
		}
		for slug, arch := range resolved {
			// Only where the lesson has no architecture yet.
			if _, err := tq.ArchitectureOfLesson(ctx, lessonIDs[slug]); err == nil {
				continue
			} else if !errors.Is(err, sql.ErrNoRows) {
				return "", err
			}
			raw, _ := json.Marshal(arch)
			if err := tq.UpsertArchitecture(ctx, store.UpsertArchitectureParams{LessonID: lessonIDs[slug], Architecture: raw}); err != nil {
				return "", err
			}
		}
		return "installed", tx.Commit()
	}

	wantGraph, _ := roundTrip(graph)
	if row, err := tq.CourseGraph(ctx, courseID); err == nil {
		var have any
		if json.Unmarshal(row.Graph, &have) == nil && reflect.DeepEqual(have, wantGraph) {
			if err := tq.DeleteCourseGraph(ctx, courseID); err != nil {
				return "", err
			}
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	for slug, arch := range resolved {
		raw, err := tq.ArchitectureOfLesson(ctx, lessonIDs[slug])
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return "", err
		}
		want, _ := roundTrip(arch)
		var have any
		if json.Unmarshal(raw, &have) == nil && reflect.DeepEqual(have, want) {
			if err := tq.DeleteArchitecture(ctx, lessonIDs[slug]); err != nil {
				return "", err
			}
		}
	}
	return "removed", tx.Commit()
}
