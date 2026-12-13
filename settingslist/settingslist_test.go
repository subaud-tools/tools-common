package settingslist

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestMatchesNameAndLineNeverValue(t *testing.T) {
	// The setting's value in the layer is "opus"; Matches never sees it.
	name, line := "Default model", "the model a new pi session starts with"
	for _, c := range []struct {
		query string
		want  bool
	}{
		{"model", true},
		{"NEW PI", true},
		{"opus", false},
	} {
		if got := Matches(name, line, c.query); got != c.want {
			t.Errorf("Matches(%q) = %v, want %v", c.query, got, c.want)
		}
	}
}

func goodList() List {
	return List{
		Tool:    "pi",
		Section: "Agents",
		Settings: []Setting{
			{Key: "defaultModel", Name: "Default model", Line: "the model a new pi session starts with",
				File: "~/.pi/agent/settings.json", Path: "defaultModel", Kind: Text, Default: ""},
			{Key: "harness", Name: "Harness", Line: "the agent a session runs",
				File: "~/.pi/agent/settings.json", Path: "harness", Kind: Choice,
				Options: []Option{{Value: "claude", Label: "Claude Code"}, {Value: "pi", Label: "pi"}}, Default: "pi"},
			{Key: "quiet", Name: "Quiet start", Line: "no banner", File: "~/.pi/agent/settings.json",
				Path: "quietStartup", Kind: OnOff, Default: false},
			{Key: "shortList", Name: "Short list", Line: "the models a session cycles through",
				File: "~/.pi/agent/settings.json", Path: "enabledModels", Kind: ListKind, Default: []string{"claude-opus-5-5"}},
			{Key: "theme", Name: "Theme per workspace", Line: "the theme each workspace's pages use",
				File: "~/.config/galley/config.json", Path: "themes", Kind: Text, PerWorkspace: true, Default: "paper"},
		},
		Elsewhere: []Elsewhere{
			{Key: "keys", Name: "Keys", Line: "W&B, TypeSafe", Where: "set in billet's vault",
				Link: "https://billet.example/vault", Open: "Open in billet"},
			{Key: "agentsMd", Name: "AGENTS.md", Line: "the repo's instructions", Where: "in the repo"},
		},
	}
}

func TestValidate(t *testing.T) {
	if err := Validate(goodList()); err != nil {
		t.Fatalf("good list: %v", err)
	}
	for _, c := range []struct {
		name  string
		key   string
		spoil func(*List)
	}{
		{"missing Line", "defaultModel", func(l *List) { l.Settings[0].Line = "" }},
		{"choice with no Options", "harness", func(l *List) { l.Settings[1].Options = nil }},
		{"Options on an onOff", "quiet", func(l *List) { l.Settings[2].Options = []Option{{Value: "x", Label: "x"}} }},
		{"duplicate Key across Setting and Elsewhere", "defaultModel", func(l *List) { l.Elsewhere[1].Key = "defaultModel" }},
		{"Link with no Open", "keys", func(l *List) { l.Elsewhere[0].Open = "" }},
		{"unknown Kind", "defaultModel", func(l *List) { l.Settings[0].Kind = "slider" }},
		{"no Default", "harness", func(l *List) { l.Settings[1].Default = nil }},
		{"onOff whose Default is a string", "quiet", func(l *List) { l.Settings[2].Default = "false" }},
		{"choice whose Default is not an option", "harness", func(l *List) { l.Settings[1].Default = "codex" }},
		{"list whose Default is a string", "shortList", func(l *List) { l.Settings[3].Default = "claude-opus-5-5" }},
		{"per-workspace whose Default is not a string", "theme", func(l *List) { l.Settings[4].Default = []string{"paper"} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := goodList()
			c.spoil(&l)
			err := Validate(l)
			if err == nil {
				t.Fatal("Validate passed")
			}
			if !strings.Contains(err.Error(), c.key) {
				t.Errorf("error %q does not name %q", err, c.key)
			}
		})
	}
}

func TestValidateTextWithEmptyDefault(t *testing.T) {
	l := goodList()
	if l.Settings[0].Kind != Text || l.Settings[0].Default != "" {
		t.Fatal("goodList's first setting is no longer text with an empty default")
	}
	if err := Validate(l); err != nil {
		t.Errorf("text with the empty string as its default: %v", err)
	}
}

// A list's default decoded from JSON arrives as []any, not []string.
func TestValidateListDefaultFromJSON(t *testing.T) {
	l := goodList()
	l.Settings[3].Default = []any{"claude-opus-5-5"}
	if err := Validate(l); err != nil {
		t.Errorf("[]any of strings: %v", err)
	}
	l.Settings[3].Default = []any{"claude-opus-5-5", 3.0}
	if err := Validate(l); err == nil || !strings.Contains(err.Error(), "shortList") {
		t.Errorf("[]any holding a number: %v, want an error naming shortList", err)
	}
}

// A Go tool may give an empty list default as a nil slice; Encode must write
// [] so Load doesn't refuse the file as having no default.
func TestEncodeNilListDefaultLoads(t *testing.T) {
	for _, c := range []struct {
		name string
		d    any
	}{{"[]string(nil)", []string(nil)}, {"[]any(nil)", []any(nil)}} {
		t.Run(c.name, func(t *testing.T) {
			l := goodList()
			l.Settings[3].Default = c.d
			b, err := Encode(l)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, FileName(l.Tool)), b, 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := Load(dir)
			if err != nil {
				t.Fatalf("Load refused what Encode wrote: %v", err)
			}
			if d, ok := got[0].Settings[3].Default.([]string); !ok || d == nil || len(d) != 0 {
				t.Errorf("default = %#v, want []string{}", got[0].Settings[3].Default)
			}
		})
	}
}

func TestEncodeLoadRoundTrip(t *testing.T) {
	cast := List{Tool: "cast", Section: "cast", Settings: []Setting{
		{Key: "port", Name: "Port", Line: "where cast serves", File: "~/.config/cast/config.json", Path: "port", Kind: Text, Default: "8080"},
	}}
	pi := goodList()
	dir := t.TempDir()
	for _, l := range []List{pi, cast} {
		b, err := Encode(l)
		if err != nil {
			t.Fatal(err)
		}
		again, err := Encode(l)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(b, again) {
			t.Errorf("%s: encoding twice gave different bytes", l.Tool)
		}
		if err := os.WriteFile(filepath.Join(dir, FileName(l.Tool)), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Sorted by Section: "Agents" before "cast".
	if want := []List{pi, cast}; !reflect.DeepEqual(got, want) {
		t.Errorf("Load = %+v, want %+v", got, want)
	}
}

func TestLoadRefuses(t *testing.T) {
	good, err := Encode(goodList())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, file, body string
	}{
		{"Tool differs from the file's name", "cast.json", string(good)},
		{"unknown field", "pi.json", strings.Replace(string(good), `"tool": "pi",`, `"tool": "pi", "value": "opus",`, 1)},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, c.file), []byte(c.body), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Load(dir)
			if err == nil {
				t.Fatal("Load passed")
			}
			if !strings.Contains(err.Error(), c.file) {
				t.Errorf("error %q does not name %s", err, c.file)
			}
		})
	}
	t.Run("missing dir", func(t *testing.T) {
		lists, err := Load(filepath.Join(t.TempDir(), "none"))
		if err != nil || len(lists) != 0 {
			t.Errorf("Load = %v, %v; want no lists and no error", lists, err)
		}
	})
}
