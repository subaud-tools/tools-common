package settingslist

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// themeSetting is galley's Theme per workspace as a choice whose options are
// the base theme, then the theme folders on this device.
func themeSetting() Setting {
	return Setting{Key: "theme", Name: "Theme per workspace", Line: "the theme each workspace's pages use",
		File: "~/.config/galley/config.json", Path: "themes", Kind: Choice, PerWorkspace: true,
		Options:     []Option{{Value: "", Label: "galley's base theme"}},
		OptionsFrom: &OptionsFrom{Folders: "~/.config/galley/themes"},
		Default:     ""}
}

func TestValidateOptionsFrom(t *testing.T) {
	l := goodList()
	l.Settings[4] = themeSetting()
	if err := Validate(l); err != nil {
		t.Fatalf("a per-workspace choice with optionsFrom: %v", err)
	}
	only := themeSetting()
	only.Options = nil
	only.PerWorkspace = false
	only.Default = ""
	// With no fixed options there is no value the default can be.
	for _, c := range []struct {
		name  string
		spoil func(*Setting)
	}{
		{"optionsFrom on a text setting", func(s *Setting) { s.Kind = Text; s.Options = nil }},
		{"optionsFrom with no folders", func(s *Setting) { s.OptionsFrom.Folders = "" }},
		{"optionsFrom with a relative folder", func(s *Setting) { s.OptionsFrom.Folders = "themes" }},
		{"default not a fixed option", func(s *Setting) { s.Default = "paper" }},
		{"no options and no optionsFrom", func(s *Setting) { s.Options = nil; s.OptionsFrom = nil }},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := goodList()
			s := themeSetting()
			c.spoil(&s)
			l.Settings[4] = s
			err := Validate(l)
			if err == nil {
				t.Fatal("Validate passed")
			}
			if !strings.Contains(err.Error(), "theme") {
				t.Errorf("error %q does not name theme", err)
			}
		})
	}
	t.Run("optionsFrom alone, default a folder", func(t *testing.T) {
		l := goodList()
		l.Settings[4] = only
		l.Settings[4].Default = "paper"
		if err := Validate(l); err == nil {
			t.Error("Validate passed: a folder's name can't be checked as the default")
		}
	})
}

func TestEncodeLoadOptionsFrom(t *testing.T) {
	l := goodList()
	l.Settings[4] = themeSetting()
	b, err := Encode(l)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"optionsFrom": {
        "folders": "~/.config/galley/themes"
      }`) {
		t.Errorf("encoded list lacks optionsFrom's shape:\n%s", b)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FileName(l.Tool)), b, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got[0].Settings[4], l.Settings[4]) {
		t.Errorf("loaded %+v, want %+v", got[0].Settings[4], l.Settings[4])
	}
}

func TestChoiceOptions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	themes := filepath.Join(home, ".config", "galley", "themes")
	s := themeSetting()
	base := []Option{{Value: "", Label: "galley's base theme"}}

	t.Run("missing folder gives the fixed options", func(t *testing.T) {
		got, err := ChoiceOptions(s)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, base) {
			t.Errorf("ChoiceOptions = %+v, want %+v", got, base)
		}
	})

	for _, d := range []string{"paper", "harbor", ".hidden"} {
		if err := os.MkdirAll(filepath.Join(themes, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(themes, "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Run("fixed options, then each folder in name order", func(t *testing.T) {
		got, err := ChoiceOptions(s)
		if err != nil {
			t.Fatal(err)
		}
		want := []Option{base[0], {Value: "harbor", Label: "harbor"}, {Value: "paper", Label: "paper"}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("ChoiceOptions = %+v, want %+v", got, want)
		}
	})

	t.Run("a choice with no optionsFrom is its options", func(t *testing.T) {
		h := goodList().Settings[1]
		got, err := ChoiceOptions(h)
		if err != nil || !reflect.DeepEqual(got, h.Options) {
			t.Errorf("ChoiceOptions = %+v, %v; want %+v", got, err, h.Options)
		}
	})
}
