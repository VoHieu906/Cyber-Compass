// Package firewall simulates an inbound firewall in front of one server. The learner edits an
// ordered rule list and a default policy; a packet takes the action of the first rule it matches,
// else the default. Nothing leaves the server: packets are data.
//
// Scenario: server {name, ip}, default (allow or deny), rules (the starting list), checkpoints.
// Checkpoint kind `traffic`: every listed packet {proto, port, source, expect} gets its expected
// verdict. Those packets are hidden from the learner, who tests their own with `test`.
package firewall

import (
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"cybercompass/internal/labs/engine"
)

// MaxRules is the longest rule list.
const MaxRules = 20

const testsKept = 20

// Engine is the firewall-rules engine.
type Engine struct{}

// Key implements engine.Engine.
func (Engine) Key() string { return "firewall-rules" }

// Description implements engine.Engine.
func (Engine) Description() string {
	return "An ordered firewall rule list and a default policy on one server. The learner adds, removes and moves rules and tests packets. Tasks are `traffic` checkpoints: test packets that must get the right verdict. Good for access control and network hardening.\n\nActions a solution or decoy sends:\n- `{\"type\": \"add_rule\", \"rule\": {\"action\": \"deny\", \"proto\": \"tcp\", \"port\": 22, \"source\": \"any\"}, \"position\": 0}` (`position` optional)\n- `{\"type\": \"remove_rule\", \"index\": 0}`\n- `{\"type\": \"move_rule\", \"from\": 1, \"to\": 0}`\n- `{\"type\": \"set_default\", \"policy\": \"deny\"}`\n- `{\"type\": \"test\", \"packet\": {\"proto\": \"tcp\", \"port\": 22, \"source\": \"203.0.113.9\"}}`\n- `{\"type\": \"answer\", \"checkpoint\": \"id\", \"value\": \"text\"}` answers an `answer` checkpoint.\n- `{\"type\": \"conclude\", \"checkpoint\": \"id\", \"option\": \"option-id\", \"cited\": [\"evidence-id\"]}` answers a `conclusion` checkpoint."
}

// CheckpointKinds implements engine.Engine.
func (Engine) CheckpointKinds() []string { return []string{"traffic"} }

// ValidateScenario implements engine.Engine.
func (Engine) ValidateScenario(sc engine.Obj) engine.Errors {
	errs := engine.Errors{}
	if !isIP(engine.Map(sc, "server")["ip"]) {
		errs.Mismatch("server.ip", "invalid_address", "The server needs an address.", "an IPv4 address such as 10.0.0.5", fmt.Sprintf("%v", engine.Map(sc, "server")["ip"]))
	}
	for i, r := range engine.Items(sc, "rules") {
		src := engine.Str(engine.AsMap(r), "source")
		if !isCIDR(src) && src != "any" {
			errs.Mismatch(engine.Path("rules", i, "source"), "invalid_address", "A rule's source is not an address.", "any, an IPv4 address or a CIDR range such as 10.0.0.0/24", fmt.Sprintf("%q", src))
		}
	}
	for i, c := range engine.Items(sc, "checkpoints") {
		for j, p := range engine.Items(engine.AsMap(c), "packets") {
			if !isIP(engine.AsMap(p)["source"]) {
				errs.Mismatch(engine.Path("checkpoints", i, "packets", j, "source"), "invalid_address", "A test packet's source is not an address.", "an IPv4 address such as 203.0.113.9", fmt.Sprintf("%v", engine.AsMap(p)["source"]))
			}
		}
	}
	return errs
}

// CitableIDs are the rules the lab starts with, numbered from 1 (a learner's own later rules are
// not evidence).
func (Engine) CitableIDs(sc engine.Obj) []string {
	var out []string
	for i := range engine.Items(sc, "rules") {
		out = append(out, fmt.Sprintf("rule-%d", i+1))
	}
	return out
}

// Citable implements engine.Engine.
func (Engine) Citable(sc, _ engine.Obj) []engine.Citable {
	var out []engine.Citable
	for i, r := range engine.Items(sc, "rules") {
		m := engine.AsMap(r)
		label := fmt.Sprintf("Rule %d: %s %s", i+1, engine.Str(m, "action"), engine.Str(m, "proto"))
		if _, ok := m["port"]; ok && m["port"] != nil {
			label += fmt.Sprintf(" %d", engine.Int(m, "port"))
		}
		out = append(out, engine.Citable{ID: fmt.Sprintf("rule-%d", i+1), Label: label + " from " + engine.Str(m, "source")})
	}
	return out
}

// Debrief implements engine.Engine.
func (Engine) Debrief(_, _ engine.Obj) engine.Obj { return nil }

// InitialState implements engine.Engine.
func (Engine) InitialState(sc engine.Obj) engine.Obj {
	rules := engine.Clone(engine.Items(sc, "rules"))
	if rules == nil {
		rules = engine.List{}
	}
	return engine.Obj{"rules": rules, "default": sc["default"], "tests": engine.List{}}
}

// Apply implements engine.Engine.
func (e Engine) Apply(_, state, action engine.Obj) (engine.Result, error) {
	rules := slices.Clone(engine.Items(state, "rules"))
	output := engine.Obj{"message": nil}
	switch engine.Str(action, "type") {
	case "add_rule":
		rule, err := normalizeRule(action["rule"])
		if err != nil {
			return engine.Result{}, err
		}
		if len(rules) >= MaxRules {
			return engine.Result{}, engine.Reject("A rule list holds at most %d rules.", MaxRules)
		}
		at := len(rules)
		if p, present := action["position"]; present && p != nil {
			n, ok := engine.IsInt(p)
			if !ok || n < 0 || n > len(rules) {
				return engine.Result{}, engine.Reject("position must be between 0 and the number of rules.")
			}
			at = n
		}
		rules = slices.Insert(rules, at, any(rule))
	case "remove_rule":
		i, err := index(rules, action["index"])
		if err != nil {
			return engine.Result{}, err
		}
		rules = slices.Delete(rules, i, i+1)
	case "move_rule":
		from, err := index(rules, action["from"])
		if err != nil {
			return engine.Result{}, err
		}
		to, err := index(rules, action["to"])
		if err != nil {
			return engine.Result{}, err
		}
		moved := rules[from]
		rules = slices.Delete(rules, from, from+1)
		rules = slices.Insert(rules, to, moved)
	case "set_default":
		p := engine.Str(action, "policy")
		if p != "allow" && p != "deny" {
			return engine.Result{}, engine.Reject("The default policy is allow or deny.")
		}
		state["default"] = p
	case "test":
		packet, msg := packetOf(action["packet"])
		if msg != "" {
			return engine.Result{}, engine.Reject("%s", msg)
		}
		verdict, matched := evaluate(rules, engine.Str(state, "default"), packet)
		output = engine.Obj{"verdict": verdict, "rule": matched}
		test := engine.Obj{"proto": packet["proto"], "port": packet["port"], "source": packet["source"], "verdict": verdict, "rule": matched}
		tests := append(engine.Items(state, "tests"), test)
		if len(tests) > testsKept {
			tests = tests[len(tests)-testsKept:]
		}
		state["tests"] = tests
	default:
		return engine.Result{}, engine.Reject("Unknown action. Use add_rule, remove_rule, move_rule, set_default or test.")
	}
	state["rules"] = rules
	return engine.Result{State: state, Output: output}, nil
}

// CheckpointPassed implements engine.Engine.
func (Engine) CheckpointPassed(_, state, cp engine.Obj) bool {
	for _, p := range engine.Items(cp, "packets") {
		packet := engine.AsMap(p)
		if verdict, _ := evaluate(engine.Items(state, "rules"), engine.Str(state, "default"), packet); verdict != engine.Str(packet, "expect") {
			return false
		}
	}
	return true
}

// PublicScenario implements engine.Engine.
func (Engine) PublicScenario(sc engine.Obj) engine.Obj {
	return engine.Obj{"server": sc["server"], "max_rules": float64(MaxRules)}
}

// View implements engine.Engine.
func (Engine) View(_, state engine.Obj) engine.Obj {
	return engine.Obj{"rules": state["rules"], "default": state["default"], "tests": state["tests"]}
}

// evaluate: the first matching rule wins, otherwise the default policy. It returns the verdict and
// the index of the rule that decided it (nil when the default did).
func evaluate(rules engine.List, def string, packet engine.Obj) (string, any) {
	for i, r := range rules {
		rule := engine.AsMap(r)
		proto := engine.Str(rule, "proto") == "any" || engine.Str(rule, "proto") == engine.Str(packet, "proto")
		port := rule["port"] == nil || engine.Int(rule, "port") == engine.Int(packet, "port")
		if proto && port && inSource(engine.Str(packet, "source"), engine.Str(rule, "source")) {
			return engine.Str(rule, "action"), float64(i)
		}
	}
	return def, nil
}

func inSource(ip, source string) bool {
	if source == "any" {
		return true
	}
	network, bits, found := strings.Cut(source, "/")
	n := 32
	if found {
		n, _ = strconv.Atoi(bits)
	}
	a, err1 := netip.ParseAddr(ip)
	b, err2 := netip.ParseAddr(network)
	if err1 != nil || err2 != nil {
		return false
	}
	p, err := a.Prefix(n)
	return err == nil && p.Contains(b)
}

func normalizeRule(v any) (engine.Obj, error) {
	rule, _ := v.(engine.Obj)
	msg := ""
	switch {
	case rule == nil:
		msg = "a rule needs action, proto, port and source"
	case engine.Str(rule, "action") != "allow" && engine.Str(rule, "action") != "deny":
		msg = "action must be allow or deny"
	case !slices.Contains([]string{"tcp", "udp", "any"}, engine.Str(rule, "proto")):
		msg = "proto must be tcp, udp or any"
	case rule["port"] != nil && !validPort(rule["port"]):
		msg = "port must be 1 to 65535, or empty for any port"
	case !isSource(rule["source"]):
		msg = "source must be any, an IPv4 address or a CIDR range such as 10.0.0.0/24"
	}
	if msg != "" {
		return nil, engine.Reject("%s", msg)
	}
	out := engine.Obj{"action": rule["action"], "proto": rule["proto"], "port": rule["port"], "source": rule["source"]}
	return out, nil
}

func isSource(v any) bool {
	s, ok := v.(string)
	return ok && (s == "any" || isCIDR(s))
}

func validPort(v any) bool {
	n, ok := engine.IsInt(v)
	return ok && n >= 1 && n <= 65535
}

func packetOf(v any) (engine.Obj, string) {
	p, _ := v.(engine.Obj)
	switch {
	case p == nil:
		return nil, "a test packet needs proto, port and source"
	case engine.Str(p, "proto") != "tcp" && engine.Str(p, "proto") != "udp":
		return nil, "a packet is tcp or udp"
	case !validPort(p["port"]):
		return nil, "a packet port is 1 to 65535"
	case !isIP(p["source"]):
		return nil, "a packet source is an IPv4 address"
	}
	return engine.Obj{"proto": p["proto"], "port": p["port"], "source": p["source"]}, ""
}

func isCIDR(s string) bool {
	ip, bits, found := strings.Cut(s, "/")
	if !found {
		return isIP(s)
	}
	n, err := strconv.Atoi(bits)
	return isIP(ip) && err == nil && n >= 0 && n <= 32 && bits != "" && bits[0] != '+' && bits[0] != '-'
}

func isIP(v any) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	a, err := netip.ParseAddr(s)
	return err == nil && a.Is4()
}

func index(rules engine.List, v any) (int, error) {
	i, ok := engine.IsInt(v)
	if !ok || i < 0 || i >= len(rules) {
		return 0, engine.Reject("There is no rule at that position.")
	}
	return i, nil
}
