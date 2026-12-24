package incident

import (
	"crypto/sha1" //nolint:gosec // a cache fingerprint, not a security hash
	"encoding/hex"
	"encoding/json"
	"slices"
	"sort"
	"sync"
)

// The state graph of an incident-response scenario (D80): every state reachable from the start,
// and for each one which outcome checkpoints can still pass. A state is a node and the values of
// the scenario's variables. The walk is bounded (MaxStates) and pure, so the validator and the
// engine read the same table, and the engine never searches while a learner plays: it looks the
// state up. The table stays on the server.

// MaxStates bounds the walk.
const MaxStates = 500

type value struct{ ID, Label string }

type variable struct {
	ID      string  `json:"id"`
	Label   string  `json:"label"`
	Initial string  `json:"initial"`
	Values  []value `json:"values"`
}

type choice struct {
	ID          string              `json:"id"`
	Label       string              `json:"label"`
	Consequence string              `json:"consequence"`
	Attacker    string              `json:"attacker"`
	Tradeoff    string              `json:"tradeoff"`
	Next        string              `json:"next"`
	Effects     map[string]string   `json:"effects"`
	Requires    []map[string]string `json:"requires"`
}

type node struct {
	ID      string   `json:"id"`
	Event   string   `json:"event"`
	Ending  bool     `json:"ending"`
	Choices []choice `json:"choices"`
}

type checkpoint struct {
	ID     string            `json:"id"`
	Kind   string            `json:"kind"`
	When   map[string]string `json:"when"`
	Ending bool              `json:"ending"`
	// Optional tasks (D118) never hold the ending back, so a run that loses one is not a dead end.
	Optional bool `json:"optional"`
}

type scenario struct {
	Variables   []variable   `json:"variables"`
	Start       string       `json:"start"`
	Nodes       []node       `json:"nodes"`
	Checkpoints []checkpoint `json:"checkpoints"`
}

func (s scenario) node(id string) (node, int) {
	for i, n := range s.Nodes {
		if n.ID == id {
			return n, i
		}
	}
	return node{}, -1
}

func (s scenario) choice(nodeID, choiceID string) choice {
	n, _ := s.node(nodeID)
	for _, c := range n.Choices {
		if c.ID == choiceID {
			return c
		}
	}
	return choice{}
}

func (s scenario) variable(id string) variable {
	for _, v := range s.Variables {
		if v.ID == id {
			return v
		}
	}
	return variable{}
}

func (v variable) valueLabel(id string) string {
	for _, x := range v.Values {
		if x.ID == id {
			return x.Label
		}
	}
	return ""
}

// outcomes are the outcome checkpoints in scenario order.
func (s scenario) outcomes() []checkpoint {
	var out []checkpoint
	for _, c := range s.Checkpoints {
		if c.Kind == "outcome" {
			out = append(out, c)
		}
	}
	return out
}

func (s scenario) initialVars() map[string]string {
	vars := map[string]string{}
	for _, v := range s.Variables {
		vars[v.ID] = v.Initial
	}
	return vars
}

// stateKey names a state; the variables are sorted so an order that was lost on the way (a stored
// state comes back with its keys reordered) does not matter.
func stateKey(node string, vars map[string]string) string {
	raw, _ := json.Marshal(vars) // encoding/json sorts map keys
	return node + "|" + string(raw)
}

func available(c choice, vars map[string]string) bool {
	if len(c.Requires) == 0 {
		return true
	}
	return slices.ContainsFunc(c.Requires, func(all map[string]string) bool { return matches(all, vars) })
}

func matches(conditions, vars map[string]string) bool {
	for k, v := range conditions {
		if got, ok := vars[k]; !ok || got != v {
			return false
		}
	}
	return true
}

func holds(c checkpoint, ending bool, vars map[string]string) bool {
	return matches(c.When, vars) && (!c.Ending || ending)
}

type row struct {
	node     string
	vars     map[string]string
	succ     map[string]string // choice id -> next state key
	ends     bool
	complete bool
	reach    []string
	depth    int  // fewest choices from the start to this state
	finished bool // every outcome holds here itself, with no further choice
}

// table is the walk of a scenario: its states in discovery order.
type table struct {
	states    map[string]*row
	order     []string
	start     string
	truncated bool
}

var (
	cacheMu sync.Mutex
	cache   = map[string]*table{}
	cacheQ  []string
)

// tableOf returns the table of a scenario, built once per fingerprint of everything it is built
// from (a changed scenario never reads an older entry).
func tableOf(s scenario) *table {
	raw, _ := json.Marshal([]any{s.Variables, s.Start, s.Nodes, s.outcomes()})
	sum := sha1.Sum(raw) //nolint:gosec // a cache key
	key := hex.EncodeToString(sum[:])
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if t, ok := cache[key]; ok {
		return t
	}
	t := build(s)
	if len(cacheQ) >= 8 {
		delete(cache, cacheQ[0])
		cacheQ = cacheQ[1:]
	}
	cache[key] = t
	cacheQ = append(cacheQ, key)
	return t
}

func build(s scenario) *table {
	outcomes := s.outcomes()
	start := stateKey(s.Start, s.initialVars())
	t := &table{states: map[string]*row{start: {node: s.Start, vars: s.initialVars(), succ: map[string]string{}}}, order: []string{start}, start: start}
	for i := 0; i < len(t.order); i++ {
		r := t.states[t.order[i]]
		n, _ := s.node(r.node)
		if n.Ending {
			continue
		}
		for _, c := range n.Choices {
			if !available(c, r.vars) {
				continue
			}
			vars := maps2(r.vars, c.Effects)
			next := stateKey(c.Next, vars)
			if _, seen := t.states[next]; !seen {
				if len(t.states) >= MaxStates {
					t.truncated = true
					continue
				}
				t.states[next] = &row{node: c.Next, vars: vars, succ: map[string]string{}, depth: r.depth + 1}
				t.order = append(t.order, next)
			}
			r.succ[c.ID] = next
		}
	}
	for _, key := range t.order {
		r := t.states[key]
		n, _ := s.node(r.node)
		r.ends = n.Ending
		all := true
		for _, c := range outcomes {
			ok := holds(c, n.Ending, r.vars)
			all = all && (ok || c.Optional)
			if ok {
				r.reach = append(r.reach, c.ID)
			}
		}
		r.complete = all
		r.finished = all
	}
	for changed := true; changed; {
		changed = false
		for i := len(t.order) - 1; i >= 0; i-- {
			r := t.states[t.order[i]]
			for _, nk := range sortedValues(r.succ) {
				next := t.states[nk]
				if !r.ends && next.ends {
					r.ends, changed = true, true
				}
				if !r.complete && next.complete {
					r.complete, changed = true, true
				}
				for _, id := range next.reach {
					if !slices.Contains(r.reach, id) {
						r.reach = append(r.reach, id)
						changed = true
					}
				}
			}
		}
	}
	return t
}

func sortedValues(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// maps2 is base with overrides applied, as a new map.
func maps2(base, overrides map[string]string) map[string]string {
	out := make(map[string]string, len(base))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range overrides {
		out[k] = v
	}
	return out
}

// shortest is the fewest choices that finish the incident (every outcome true at once), or -1 when
// none does. The walk is breadth first, so a state's depth is its shortest way from the start.
func (t *table) shortest() int {
	best := -1
	for _, r := range t.states {
		if r.finished && (best < 0 || r.depth < best) {
			best = r.depth
		}
	}
	return best
}
