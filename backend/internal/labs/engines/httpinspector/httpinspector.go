// Package httpinspector simulates a web application the learner inspects and replays requests
// against. Requests never leave the server: each is matched against the scenario's routes, which
// answer with canned responses. The learner sees recorded exchanges and their own session cookie;
// the routes stay hidden.
package httpinspector

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"cybercompass/internal/labs/engine"
)

const (
	maxPath  = 200
	maxPairs = 10
	maxValue = 500
	maxBody  = 2000
	sentKept = 20
)

var (
	methods   = []string{"GET", "POST", "PUT", "DELETE"}
	nameRe    = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	badPathRe = regexp.MustCompile(`[\s\x00-\x1F]`)
)

// Engine is the http-inspector engine.
type Engine struct{}

// Key implements engine.Engine.
func (Engine) Key() string { return "http-inspector" }

// Description implements engine.Engine.
func (Engine) Description() string {
	return "A simulated web application. The learner reads recorded exchanges and sends their own requests, answered from the scenario's routes (never the network). Tasks are `request` (a route answered with success) or typed answers. Good for sessions, cookies, headers and access control flaws. Each method and path has exactly one route (the validator refuses two), so a route that needs a cookie answers 401 without it and a lab cannot offer two variants of one path.\n\nActions a solution or decoy sends:\n- `{\"type\": \"send\", \"request\": {\"method\": \"GET\", \"path\": \"/api/orders/1002\", \"cookies\": {\"session\": \"value\"}}}` (`headers` and `body` optional).\n- `{\"type\": \"answer\", \"checkpoint\": \"id\", \"value\": \"text\"}` answers an `answer` checkpoint.\n- `{\"type\": \"conclude\", \"checkpoint\": \"id\", \"option\": \"option-id\", \"cited\": [\"evidence-id\"]}` answers a `conclusion` checkpoint."
}

// CheckpointKinds implements engine.Engine.
func (Engine) CheckpointKinds() []string { return []string{"request"} }

// ValidateScenario implements engine.Engine.
func (Engine) ValidateScenario(sc engine.Obj) engine.Errors {
	errs := engine.Errors{}
	var ids []string
	for i, r := range engine.Items(sc, "routes") {
		id := engine.Str(engine.AsMap(r), "id")
		if slices.Contains(ids, id) {
			errs.Mismatch(engine.Path("routes", i, "id"), "duplicate_id", "Two routes share an id.", "a different id for every route", fmt.Sprintf("%q used again", id))
		}
		ids = append(ids, id)
	}
	// Two routes with one method and path would leave the second unreachable (the first match
	// answers), so the lab is ambiguous: refuse it, at the later route.
	seen := map[string]bool{}
	for i, r := range engine.Items(sc, "routes") {
		route := engine.AsMap(r)
		key := engine.Str(route, "method") + " " + engine.Str(route, "path")
		if seen[key] {
			errs.Mismatch(engine.Path("routes", i, "path"), "duplicate_route", "Another route already answers this method and path, so this one could never be reached.", "each method and path to have one route", fmt.Sprintf("%s twice", key))
		}
		seen[key] = true
	}
	for i, c := range engine.Items(sc, "checkpoints") {
		cp := engine.AsMap(c)
		if engine.Str(cp, "kind") == "request" && !slices.Contains(ids, engine.Str(cp, "route")) {
			errs.Mismatch(engine.Path("checkpoints", i, "route"), "unknown_reference", "A request checkpoint names a route that does not exist.", "the id of one of the routes: "+strings.Join(ids, ", "), fmt.Sprintf("%q", engine.Str(cp, "route")))
		}
	}
	return errs
}

// CitableIDs are the recorded exchanges, numbered from 1.
func (Engine) CitableIDs(sc engine.Obj) []string {
	var out []string
	for i := range engine.Items(sc, "captured") {
		out = append(out, fmt.Sprintf("exchange-%d", i+1))
	}
	return out
}

// Citable implements engine.Engine.
func (Engine) Citable(sc, _ engine.Obj) []engine.Citable {
	var out []engine.Citable
	for i, x := range engine.Items(sc, "captured") {
		m := engine.AsMap(x)
		req, resp := engine.Map(m, "request"), engine.Map(m, "response")
		out = append(out, engine.Citable{ID: fmt.Sprintf("exchange-%d", i+1),
			Label: fmt.Sprintf("Exchange %d: %s %s → %d", i+1, engine.Str(req, "method"), engine.Str(req, "path"), engine.Int(resp, "status"))})
	}
	return out
}

// Debrief implements engine.Engine.
func (Engine) Debrief(_, _ engine.Obj) engine.Obj { return nil }

// InitialState implements engine.Engine.
func (Engine) InitialState(engine.Obj) engine.Obj {
	return engine.Obj{"sent": engine.List{}, "hits": engine.List{}}
}

// Apply implements engine.Engine.
func (Engine) Apply(sc, state, action engine.Obj) (engine.Result, error) {
	if engine.Str(action, "type") != "send" {
		return engine.Result{}, engine.Reject("Unknown action. Use send.")
	}
	req, err := request(action["request"])
	if err != nil {
		return engine.Result{}, err
	}
	resp, routeID := respond(sc, req)
	hits := engine.Strings(state, "hits")
	if routeID != "" && engine.Int(resp, "status") >= 200 && engine.Int(resp, "status") < 300 && !slices.Contains(hits, routeID) {
		hits = append(hits, routeID)
	}
	sent := append(engine.Items(state, "sent"), engine.Obj{"request": req, "status": resp["status"]})
	if len(sent) > sentKept {
		sent = sent[len(sent)-sentKept:]
	}
	state["hits"], state["sent"] = engine.ToList(hits), sent
	return engine.Result{State: state, Output: engine.Obj{"response": resp}}, nil
}

// CheckpointPassed implements engine.Engine.
func (Engine) CheckpointPassed(_, state, cp engine.Obj) bool {
	return slices.Contains(engine.Strings(state, "hits"), engine.Str(cp, "route"))
}

// PublicScenario implements engine.Engine.
func (Engine) PublicScenario(sc engine.Obj) engine.Obj {
	captured := engine.Items(sc, "captured")
	if captured == nil {
		captured = engine.List{}
	}
	return engine.Obj{"app": sc["app"], "session": sc["session"], "captured": captured, "methods": engine.ToList(methods)}
}

// View implements engine.Engine.
func (Engine) View(_, state engine.Obj) engine.Obj { return engine.Obj{"sent": state["sent"]} }

// respond finds the route that answers, and its id ("" when none did).
func respond(sc, req engine.Obj) (engine.Obj, string) {
	for _, r := range engine.Items(sc, "routes") {
		route := engine.AsMap(r)
		if engine.Str(route, "method") != engine.Str(req, "method") || engine.Str(route, "path") != engine.Str(req, "path") {
			continue
		}
		if cookie := engine.Map(route, "cookie"); cookie != nil {
			if engine.Str(engine.Map(req, "cookies"), engine.Str(cookie, "name")) != engine.Str(cookie, "value") {
				if u := engine.Map(route, "unauthorized"); u != nil {
					return u, ""
				}
				return engine.Obj{"status": float64(401), "headers": engine.Obj{"Content-Type": "application/json"}, "body": `{"error":"Sign in first."}`}, ""
			}
		}
		return engine.Map(route, "response"), engine.Str(route, "id")
	}
	if nf := engine.Map(sc, "not_found"); nf != nil {
		return nf, ""
	}
	return engine.Obj{"status": float64(404), "headers": engine.Obj{"Content-Type": "text/plain"}, "body": "Not Found"}, ""
}

func request(v any) (engine.Obj, error) {
	r, _ := v.(engine.Obj)
	method, _ := r["method"].(string)
	if r == nil || !slices.Contains(methods, method) {
		return nil, engine.Reject("The method must be one of %s.", strings.Join(methods, ", "))
	}
	path, ok := r["path"].(string)
	if !ok || !strings.HasPrefix(path, "/") || len(path) > maxPath || badPathRe.MatchString(path) {
		return nil, engine.Reject("The path starts with / and has no spaces (at most %d characters).", maxPath)
	}
	headers, err := pairs(r["headers"], "headers")
	if err != nil {
		return nil, err
	}
	cookies, err := pairs(r["cookies"], "cookies")
	if err != nil {
		return nil, err
	}
	body := ""
	if b, present := r["body"]; present && b != nil {
		s, ok := b.(string)
		if !ok || len(s) > maxBody {
			return nil, engine.Reject("The body may hold at most %d characters.", maxBody)
		}
		body = s
	}
	return engine.Obj{"method": method, "path": path, "headers": headers, "cookies": cookies, "body": body}, nil
}

func pairs(v any, what string) (engine.Obj, error) {
	out := engine.Obj{}
	if v == nil {
		return out, nil
	}
	m, ok := v.(engine.Obj)
	if !ok || len(m) > maxPairs {
		return nil, engine.Reject("At most %d %s.", maxPairs, what)
	}
	for name, val := range m {
		s, ok := val.(string)
		if !nameRe.MatchString(name) || !ok || len(s) > maxValue {
			return nil, engine.Reject("Each of the %s needs a name (letters, digits, - _ .) and a value of at most %d characters.", what, maxValue)
		}
		out[name] = s
	}
	return out, nil
}
