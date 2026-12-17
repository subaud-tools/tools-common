// Package setupcheck is the one shape of kempt's check: whether a machine,
// and each workspace on it, is set up as its config says, and what isn't.
// kempt works it out (kempt check --json, and kempt serve), and billet,
// kempt's own page and the shared Settings page read it; wire.d.ts is
// generated from these types, so a change fails every reader's build.
package setupcheck

import "time"

// Scope is what a Check is about.
type Scope string

const (
	Machine   Scope = "machine"
	Workspace Scope = "workspace"
)

// Values is every scope, for wiregen.
func (Scope) Values() []string { return []string{string(Machine), string(Workspace)} }

// State is a Check's answer.
type State string

const (
	// AsConfig: set up as its config says.
	AsConfig State = "asConfig"
	// Differs: at least one Item isn't as the config says.
	Differs State = "differs"
	// NotChecked: not checked yet (a stopped billet workspace, until it runs).
	NotChecked State = "notChecked"
)

// Values is every state, for wiregen.
func (State) Values() []string {
	return []string{string(AsConfig), string(Differs), string(NotChecked)}
}

// Kind is what one Item is.
type Kind string

const (
	// Changed: changed here by hand, in what a pulled layer puts there.
	Changed Kind = "changed"
	// ToApply: an edit or a step waiting to apply.
	ToApply Kind = "toApply"
	// Problem: one of kempt doctor's problems.
	Problem Kind = "problem"
	// Held: a layer's update held back (Layer names it).
	Held Kind = "held"
	// Missing: a piece a workspace's layers bring isn't in its folder.
	Missing Kind = "missing"
)

// Values is every kind, in the order Line names them.
func (Kind) Values() []string {
	return []string{string(Changed), string(Missing), string(Problem), string(ToApply), string(Held)}
}

// Item is one thing that isn't as the config says.
type Item struct {
	Kind Kind `json:"kind"`
	// What it is: "~/.claude/agents/worker.md", "galley server".
	What string `json:"what"`
	// Layer is the layer it comes from.
	Layer string `json:"layer,omitempty"`
	// Detail is what differs: "2 lines added here".
	Detail string `json:"detail,omitempty"`
	// Key is a stable id the page links to and asks an agent about.
	Key string `json:"key"`
}

// Check is one machine's or one workspace's answer.
type Check struct {
	Scope Scope `json:"scope"`
	// Name: "This device", "timewalk".
	Name string `json:"name"`
	// Folder is a workspace's folder on this machine.
	Folder    string    `json:"folder,omitempty"`
	State     State     `json:"state"`
	Items     []Item    `json:"items"`
	CheckedAt time.Time `json:"checkedAt"`
	// Page is the path on kempt's page that mends it: "#layers/changed",
	// "#workspaces/timewalk".
	Page string `json:"page"`
}

// Report is everything one kempt check gives: the machine, then each
// workspace on it.
type Report struct {
	// Kempt is kempt's version.
	Kempt      string  `json:"kempt"`
	Machine    Check   `json:"machine"`
	Workspaces []Check `json:"workspaces"`
}

// StateFor is the state of a checked machine or workspace with these items.
func StateFor(items []Item) State {
	if len(items) == 0 {
		return AsConfig
	}
	return Differs
}
