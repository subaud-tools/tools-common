package castroots

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrHeld matches AddWorkspace's error for a folder another workspace's
// line already names.
var ErrHeld = errors.New("the folder is in another workspace")

// AddWorkspace writes folder into the roots file as a folder of the
// workspace name, and for a workspace the file does not have yet that
// names a place (owner/repo), its plans line after it. An empty name is
// folder's base name.
//
// The lines are WithWorkspace's, with ~ as this process's $HOME (Expand);
// the file is made when missing and the new file replaces it by a rename.
// Refused besides as WithWorkspace refuses: a folder that does not exist.
func AddWorkspace(folder, name, place string) error {
	folder = strings.TrimSpace(folder)
	if folder == "" {
		return errors.New("no folder to add")
	}
	target := Expand(folder)
	if !filepath.IsAbs(target) {
		return fmt.Errorf("%s is not a folder's whole path", folder)
	}
	if fi, err := os.Stat(target); err != nil || !fi.IsDir() {
		return fmt.Errorf("%s is not a folder", folder)
	}
	path := Path()
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real // a roots file that is a link stays one
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	out, changed, err := WithWorkspace(data, folder, name, place, Expand)
	if err != nil || !changed {
		return err
	}
	return replaceFile(path, out)
}

// WithWorkspace is the roots file data with folder written as a folder of
// the workspace name, and for a workspace data does not have yet that
// names a place (owner/repo), its plans line after it, and whether that
// changed anything. An empty name is folder's base name. expand turns a
// written path into a whole one: Expand for this process, or a caller's
// own for another person's file (billet-agent writes as the person).
//
// The line is workspace(<name>):<folder>, or workspace:<folder> when name
// is the folder's base name; folder is written as given (~/code/shop-api
// stays so). Every line data has is kept byte for byte.
//
// Nothing changes when a line already puts folder in that workspace, nor
// is a place then, or for a workspace data already has: place is only a
// new workspace's. Refused: a folder not given from / or ~, a folder
// another workspace's line names (ErrHeld; a folder inside another
// workspace's folder is fine), a name that is not a plain name, and a
// place that is not owner/repo. Whether folder exists is the caller's to
// check.
func WithWorkspace(data []byte, folder, name, place string, expand func(string) string) ([]byte, bool, error) {
	folder = strings.TrimSpace(folder)
	if folder == "" {
		return nil, false, errors.New("no folder to add")
	}
	target := expand(folder)
	if !filepath.IsAbs(target) {
		return nil, false, fmt.Errorf("%s is not a folder's whole path", folder)
	}
	base := filepath.Base(target)
	if name == "" {
		name = base
	}
	// A base name is written with no brackets, so only a name that goes in
	// brackets (the line's, or the plans line's) has to be a plain one.
	if (name != base || place != "") && !plainName(name) {
		return nil, false, fmt.Errorf("%q is not a workspace name: use letters, digits, '.', '-' and '_'", name)
	}
	if place != "" && !plainPlace(place) {
		return nil, false, fmt.Errorf("%q is not a place: write it owner/repo", place)
	}

	isNew := true
	targets := forms(target)
	for _, l := range Parse(data) {
		switch l.Kind {
		case KindPlans:
			if l.Name == name {
				isNew = false
			}
		case KindWorkspace:
			p := expand(l.Path)
			held := lineName(l, p)
			if held == name {
				isNew = false
			}
			if !same(forms(p), targets) {
				continue
			}
			if held == name {
				return data, false, nil
			}
			return nil, false, fmt.Errorf("%s is already in the workspace %s: %w", folder, held, ErrHeld)
		}
	}

	var b strings.Builder
	b.Write(data)
	if len(data) > 0 && data[len(data)-1] != '\n' {
		b.WriteByte('\n')
	}
	if name == base {
		b.WriteString(Prefixes[0] + folder + "\n")
	} else {
		b.WriteString("workspace(" + name + "):" + folder + "\n")
	}
	if isNew && place != "" {
		b.WriteString("plans(" + name + "):" + place + "\n")
	}
	return []byte(b.String()), true, nil
}

// same reports whether two folders' forms share one.
func same(a, b []string) bool {
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}

// replaceFile writes data as path through a temp file beside it and a
// rename, keeping path's mode (0644 for a new file) and making its folder.
func replaceFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	f, err := os.CreateTemp(dir, ".roots-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}
