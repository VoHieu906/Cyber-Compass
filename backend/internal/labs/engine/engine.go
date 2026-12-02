// Package engine is what every lab engine implements (ARCHITECTURE §7, D28). Engines are pure
// in-memory functions of (scenario, state, action): they never run a process, touch the real file
// system or use the network (§7.1, checked by the safety test in internal/labs). Scenarios,
// states and actions are decoded JSON (maps, lists, strings, float64, bool), so a state is stored
// as it is.
package engine

import "fmt"

// Obj is a decoded JSON object; List a decoded JSON array.
type (
	Obj  = map[string]any
	List = []any
)

// The bounds every lab action runs within (§7.1).
const (
	MaxCommandLength = 500
	MaxPipeStages    = 5
	MaxOutputBytes   = 64 * 1024
	MaxStateBytes    = 256 * 1024
	MaxPatternLength = 100
	MaxAnswerLength  = 200
	// ActionsPerMinute is the learner's limit on the action endpoint (Phase 8).
	ActionsPerMinute = 60
)

// Rejected is a malformed or out-of-bounds action: the action endpoint answers 422 with the
// message under `action`. A command a real tool would answer with an error (an unknown command,
// unsupported syntax) is output, not a Rejected.
type Rejected struct{ Message string }

func (e *Rejected) Error() string { return e.Message }

// Reject builds a Rejected.
func Reject(format string, args ...any) error {
	return &Rejected{Message: fmt.Sprintf(format, args...)}
}

// Result of one action: the new state and what the learner sees of it.
type Result struct {
	State  Obj
	Output Obj
}

// Citable is something a learner may cite as evidence in a conclusion, with the label to show.
type Citable struct{ ID, Label string }

// Engine is one kind of simulation.
type Engine interface {
	Key() string
	// Description says what the engine simulates and what a lab on it is about, for the AI lab
	// guide (D81): a few sentences of plain Markdown, including the actions a solution sends.
	Description() string
	// ValidateScenario says what a JSON Schema cannot about a scenario that already fits its schema
	// (D76): references between its parts, address syntax, size budgets. Messages by path inside
	// the scenario (`checkpoints.0.path`); empty when valid.
	ValidateScenario(scenario Obj) map[string][]string
	// CheckpointKinds are the kinds this engine evaluates, besides `answer` and `conclusion`.
	CheckpointKinds() []string
	InitialState(scenario Obj) Obj
	// Apply runs one action on a state it may change; the caller passes a copy.
	Apply(scenario, state, action Obj) (Result, error)
	CheckpointPassed(scenario, state, checkpoint Obj) bool
	// CitableIDs is every id a `conclusion` could cite; empty opts the engine out of conclusions.
	CitableIDs(scenario Obj) []string
	// Citable is what the learner may cite right now, a subset of CitableIDs.
	Citable(scenario, state Obj) []Citable
	// Debrief is what a learner may read once the lab is complete; nil when there is none.
	Debrief(scenario, state Obj) Obj
	// PublicScenario is what the learner may see of the scenario: never answers or hidden data.
	PublicScenario(scenario Obj) Obj
	// View is the learner's view of the state.
	View(scenario, state Obj) Obj
}
