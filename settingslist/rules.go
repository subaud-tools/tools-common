package settingslist

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Folder is the folder under kempt's config dir where each tool's kempt
// package places its list: <kempt's config dir>/settings/<tool>.json.
const Folder = "settings"

// FileName is the name of tool's list in Folder.
func FileName(tool string) string { return tool + ".json" }

// Validate says whether l is a list kempt can show: Tool and Section set;
// every Setting with Key, Name, Line, File, Path and a known Kind, with
// Options or OptionsFrom (or both) for a choice and only for a choice,
// OptionsFrom's Folders a "~/" or absolute path, and a Default that fits its
// Kind (checkDefault: a choice's is one of its fixed Options); every Elsewhere with Key, Name
// and Where, and Open set exactly when Link is; Keys unique across Settings
// and Elsewhere. Each error names the key it is about.
func Validate(l List) error {
	if l.Tool == "" {
		return errors.New("settings list: tool is not set")
	}
	if l.Section == "" {
		return fmt.Errorf("settings list %s: section is not set", l.Tool)
	}
	seen := map[string]bool{}
	key := func(k string) error {
		if k == "" {
			return fmt.Errorf("settings list %s: a setting has no key", l.Tool)
		}
		if seen[k] {
			return fmt.Errorf("settings list %s: key %q is used twice", l.Tool, k)
		}
		seen[k] = true
		return nil
	}
	for _, s := range l.Settings {
		if err := key(s.Key); err != nil {
			return err
		}
		for _, f := range []struct{ name, v string }{
			{"name", s.Name}, {"line", s.Line}, {"file", s.File}, {"path", s.Path},
		} {
			if f.v == "" {
				return fmt.Errorf("settings list %s: setting %q has no %s", l.Tool, s.Key, f.name)
			}
		}
		if !slices.Contains(s.Kind.Values(), string(s.Kind)) {
			return fmt.Errorf("settings list %s: setting %q has unknown kind %q", l.Tool, s.Key, s.Kind)
		}
		if s.Kind == Choice && len(s.Options) == 0 && s.OptionsFrom == nil {
			return fmt.Errorf("settings list %s: choice setting %q has no options", l.Tool, s.Key)
		}
		if s.Kind != Choice && len(s.Options) > 0 {
			return fmt.Errorf("settings list %s: setting %q has options but is not a choice", l.Tool, s.Key)
		}
		if s.Kind != Choice && s.OptionsFrom != nil {
			return fmt.Errorf("settings list %s: setting %q has optionsFrom but is not a choice", l.Tool, s.Key)
		}
		if f := s.OptionsFrom; f != nil && !strings.HasPrefix(f.Folders, "~/") && !filepath.IsAbs(f.Folders) {
			return fmt.Errorf("settings list %s: setting %q has optionsFrom folders %q, not a ~/ or absolute path", l.Tool, s.Key, f.Folders)
		}
		if err := checkDefault(s); err != nil {
			return fmt.Errorf("settings list %s: setting %q %w", l.Tool, s.Key, err)
		}
	}
	for _, e := range l.Elsewhere {
		if err := key(e.Key); err != nil {
			return err
		}
		if e.Name == "" {
			return fmt.Errorf("settings list %s: elsewhere %q has no name", l.Tool, e.Key)
		}
		if e.Where == "" {
			return fmt.Errorf("settings list %s: elsewhere %q has no where", l.Tool, e.Key)
		}
		if (e.Link == "") != (e.Open == "") {
			return fmt.Errorf("settings list %s: elsewhere %q needs link and open together", l.Tool, e.Key)
		}
	}
	return nil
}

// checkDefault says whether s.Default fits s's kind: a string for text and
// choice (one of Options for a choice), a bool for onOff, a list of strings
// for list ([]string, or []any of strings as JSON decodes it); a
// per-workspace setting's default is the string each workspace gets.
func checkDefault(s Setting) error {
	switch d := s.Default; {
	case d == nil:
		return errors.New("has no default")
	case s.PerWorkspace:
		if _, ok := d.(string); !ok {
			return fmt.Errorf("is per workspace: its default %v is not a string", d)
		}
	}
	switch s.Kind {
	case Text, Choice:
		v, ok := s.Default.(string)
		if !ok {
			return fmt.Errorf("default %v is not a string", s.Default)
		}
		if s.Kind == Choice && !slices.ContainsFunc(s.Options, func(o Option) bool { return o.Value == v }) {
			// A folder's name can't be checked here: optionsFrom's default is a fixed option.
			return fmt.Errorf("default %q is not one of its fixed options", v)
		}
	case OnOff:
		if _, ok := s.Default.(bool); !ok {
			return fmt.Errorf("default %v is not true or false", s.Default)
		}
	case ListKind:
		if _, ok := stringList(s.Default); !ok {
			return fmt.Errorf("default %v is not a list of strings", s.Default)
		}
	}
	return nil
}

// ChoiceOptions is s's answers on this device: its fixed Options, then, with
// OptionsFrom, each folder in OptionsFrom.Folders ("~/" is the home folder) in
// name order, hidden ones skipped and a name a fixed option already has
// skipped, each folder's name its value and its label. A missing path adds
// none; a path that can't be read is an error. A reader calls it each time it
// shows the choice, so a folder added since shows without a restart.
func ChoiceOptions(s Setting) ([]Option, error) {
	opts := slices.Clone(s.Options)
	if s.OptionsFrom == nil {
		return opts, nil
	}
	dir := s.OptionsFrom.Folders
	if rest, ok := strings.CutPrefix(dir, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return opts, err
		}
		dir = filepath.Join(home, rest)
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return opts, nil
	}
	if err != nil {
		return opts, err
	}
	for _, e := range entries { // ReadDir sorts by name
		name := e.Name()
		if strings.HasPrefix(name, ".") || slices.ContainsFunc(opts, func(o Option) bool { return o.Value == name }) {
			continue
		}
		// A link to a folder counts as a folder.
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || !info.IsDir() {
			continue
		}
		opts = append(opts, Option{Value: name, Label: name})
	}
	return opts, nil
}

// listDefaults is settings, copied, with each list's default as a non-nil
// []string: a nil slice would encode as null, which Load refuses as no
// default, and a JSON array decodes as []any.
func listDefaults(settings []Setting) []Setting {
	out := slices.Clone(settings)
	for i, st := range out {
		if st.Kind == ListKind {
			out[i].Default, _ = stringList(st.Default)
		}
	}
	return out
}

// stringList is d as a non-nil []string when it is a []string, or a []any holding only
// strings (a JSON array decoded into an any).
func stringList(d any) ([]string, bool) {
	switch v := d.(type) {
	case []string:
		if v == nil {
			return []string{}, true
		}
		return v, true
	case []any:
		out := make([]string, 0, len(v))
		for _, e := range v {
			str, ok := e.(string)
			if !ok {
				return nil, false
			}
			out = append(out, str)
		}
		return out, true
	}
	return nil, false
}

// Encode is l as the bytes a tool writes: validated, indented JSON with a
// trailing newline, so the same list always gives the same bytes.
func Encode(l List) ([]byte, error) {
	if err := Validate(l); err != nil {
		return nil, err
	}
	l.Settings = listDefaults(l.Settings)
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// Load reads every *.json list in dir, sorted by Section then Tool. A missing
// dir is no lists and no error; a file that doesn't decode (unknown fields
// refused), validate, or whose Tool isn't its name is an error naming the
// file, so kempt can show it rather than drop it.
func Load(dir string) ([]List, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var lists []List
	for _, p := range paths {
		l, err := loadFile(p)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		lists = append(lists, l)
	}
	slices.SortFunc(lists, func(a, b List) int {
		return cmp.Or(cmp.Compare(a.Section, b.Section), cmp.Compare(a.Tool, b.Tool))
	})
	return lists, nil
}

func loadFile(path string) (List, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return List{}, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var l List
	if err := dec.Decode(&l); err != nil {
		return List{}, err
	}
	if err := Validate(l); err != nil {
		return List{}, err
	}
	// A list's default decodes as []any; give it back as the []string a tool wrote.
	l.Settings = listDefaults(l.Settings)
	if want := strings.TrimSuffix(filepath.Base(path), ".json"); l.Tool != want {
		return List{}, fmt.Errorf("tool %q is not the file's name %q", l.Tool, want)
	}
	return l, nil
}

// Matches is the one find rule: query, ignoring case, in a setting's name or
// line, and nothing else. kempt calls it for each Setting, each Elsewhere and
// the kit's own controls (light or dark); it never sees a value, so a value
// can't be searched.
func Matches(name, line, query string) bool {
	q := strings.ToLower(query)
	return strings.Contains(strings.ToLower(name), q) || strings.Contains(strings.ToLower(line), q)
}
