// Package settingslist is the one shape of the settings list each tool ships
// with its kempt package: placed at ~/.config/kempt/settings/<tool>.json and
// read by kempt's Layers, which shows, finds and groups every setting from
// these lists, so no list is kept in kempt. wire.d.ts is generated from these
// types, so a change fails every reader's build.
//
// A choice's answers are its fixed options, its options from a folder on the
// device, or both: "optionsFrom": {"folders": "~/.config/galley/themes"} adds
// each folder in that path (by name, hidden ones skipped) after the fixed
// "options", each folder's name its value and its label. A reader resolves
// them on the device each time it shows the choice, with ChoiceOptions; a
// missing path adds none. Since a folder's contents aren't known when a list
// is checked, a choice with optionsFrom has its default among its fixed
// options: galley's base theme, {"value": "", "label": "galley's base theme"}.
package settingslist

// Kind is how a setting is edited.
type Kind string

const (
	// Text: a free line of text.
	Text Kind = "text"
	// Choice: one of the setting's Options.
	Choice Kind = "choice"
	// OnOff: on or off.
	OnOff Kind = "onOff"
	// ListKind: a list of lines.
	ListKind Kind = "list"
)

// Values is every kind, for wiregen.
func (Kind) Values() []string {
	return []string{string(Text), string(Choice), string(OnOff), string(ListKind)}
}

// Option is one answer a choice setting takes.
type Option struct {
	Value string `json:"value"` // what is written to the file: "claude"
	Label string `json:"label"` // what the page shows: "Claude Code"
}

// OptionsFrom is where a choice finds more answers on the device.
type OptionsFrom struct {
	// Folders is a path, "~/" for the home folder or absolute, whose folders
	// are answers: "~/.config/galley/themes".
	Folders string `json:"folders"`
}

// Setting is one setting kept in a file your kempt layers write.
type Setting struct {
	Key     string   `json:"key"`               // stable id, unique in the list: "defaultModel"
	Name    string   `json:"name"`              // "Default model"
	Line    string   `json:"line"`              // one line on what it does
	File    string   `json:"file"`              // the file it lives in: "~/.pi/agent/settings.json"
	Path    string   `json:"path"`              // dotted key path in that file: "defaultModel"
	Kind    Kind     `json:"kind"`              // how it is edited
	Options []Option `json:"options,omitempty"` // choice only: its fixed answers, shown first
	// OptionsFrom adds the folders in a path on the device as a choice's
	// answers, after Options (choice only; see the package doc).
	OptionsFrom  *OptionsFrom `json:"optionsFrom,omitempty"`
	PerWorkspace bool         `json:"perWorkspace,omitempty"` // Path holds one value per workspace name: galley's theme
	// Default is the value the tool uses when the file holds none, as the
	// file holds it: a string for text and choice (one of Options for a
	// choice), true or false for onOff, a list of strings for list; for a
	// per-workspace setting, the string each workspace gets. A text setting
	// whose tool has no default of its own has "". Decoded from JSON a list
	// is []any; Load gives it back as []string. Validate requires it and
	// checks it fits Kind; on the wire it is unknown, so a page narrows it.
	Default any `json:"default"`
}

// Elsewhere is one setting kept outside your layers, shown read-only on
// Layers' Kept elsewhere card with a link to where it is kept.
type Elsewhere struct {
	Key   string `json:"key"`            // stable id, unique in the list
	Name  string `json:"name"`           // "Keys"
	Line  string `json:"line"`           // "W&B, TypeSafe"
	Where string `json:"where"`          // "set in billet's vault", "in the repo"
	Link  string `json:"link,omitempty"` // where to change it; per-repo files have none
	Open  string `json:"open,omitempty"` // the link's words: "Open in billet"; set with Link
}

// List is one tool's settings: one row of Layers' "Settings of" index.
type List struct {
	Tool      string      `json:"tool"`                // the file's name and the package's tool: "pi", "cast"
	Section   string      `json:"section"`             // the index row it sits under: "Agents", "cast", "Pages"
	Settings  []Setting   `json:"settings"`            // the settings your layers write
	Elsewhere []Elsewhere `json:"elsewhere,omitempty"` // settings kept outside your layers
}
