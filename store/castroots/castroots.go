// Package castroots reads cast's roots file (~/.config/cast/roots, or
// $XDG_CONFIG_HOME/cast/roots), which names the folders cast, billet and
// the workspace package know as workspaces. Each line is one of:
//
//   - a bare path: a root, whose every folder is a workspace named by its
//     base name;
//   - workspace:<path>: the folder itself is a workspace, named by its base
//     name. A line written with the older word before the colon is read the
//     same, so cast can find it and rewrite it as workspace:.
//   - workspace(<name>):<path>: the folder is one of the folders of the
//     workspace <name>. Several lines may give one name, and so may a
//     workspace:<path> line whose base name it is.
//   - plans(<name>):<owner>/<repo>: the place the workspace <name>'s specs
//     and plans are published.
//
// A name is a plain name: letters, digits, '.', '-' and '_'. A line that
// only looks like one of the last two (another character in the name, a
// place that is not owner/repo) is read as a bare path, as it was before
// they were added.
//
// Blank lines and lines starting with # are skipped; a leading ~ is the
// home folder and $VAR is expanded.
package castroots

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"

	tools "github.com/subaud-tools/tools-common"
)

// ErrNoRoots is Load's error when the roots file is missing or names no
// folder that exists.
var ErrNoRoots = errors.New("no workspace roots configured")

// Kind is what a roots line names.
type Kind string

const (
	// KindRoot is a bare path: a folder whose folders are workspaces.
	KindRoot Kind = "root"
	// KindWorkspace is a workspace: line (or one in the older word): the
	// folder itself.
	KindWorkspace Kind = "workspace"
	// KindPlans is a plans(<name>):<owner>/<repo> line: where the workspace
	// Name's specs and plans are published. It names no folder: Path is
	// empty and Place is the owner/repo.
	KindPlans Kind = "plans"
)

// Prefixes are the line prefixes that name one workspace folder: workspace:
// first, then the older word, still read so a roots file written before can
// be rewritten.
var Prefixes = []string{"workspace:", "project:"}

// Line is one roots line as written: Path is not expanded. Name is the
// name written in brackets, empty on a line with none (a workspace:<path>
// line is named by its path's base name). Place is a plans line's
// owner/repo, empty on every other line.
type Line struct {
	Kind  Kind
	Path  string
	Name  string
	Place string
}

// plainName reports whether s is a name a line may carry in brackets, or
// one half of a place: letters, digits, '.', '-' and '_', at least one.
func plainName(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}

// plainPlace reports whether s is owner/repo, each a plain name.
func plainPlace(s string) bool {
	owner, repo, ok := strings.Cut(s, "/")
	return ok && plainName(owner) && plainName(repo)
}

// named cuts word(<name>): off the front of line: the name and what
// follows the colon, trimmed; false when line does not start that way with
// a plain name.
func named(line, word string) (name, rest string, ok bool) {
	after, ok := strings.CutPrefix(line, word+"(")
	if !ok {
		return "", "", false
	}
	name, rest, ok = strings.Cut(after, "):")
	if !ok || !plainName(name) {
		return "", "", false
	}
	return name, strings.TrimSpace(rest), true
}

// ParseLine reads one line of the roots file; false for a blank line, a
// comment, or a prefix with no path after it.
func ParseLine(line string) (Line, bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return Line{}, false
	}
	if name, rest, ok := named(line, "workspace"); ok {
		if rest == "" {
			return Line{}, false
		}
		return Line{Kind: KindWorkspace, Path: rest, Name: name}, true
	}
	if name, rest, ok := named(line, "plans"); ok && plainPlace(rest) {
		return Line{Kind: KindPlans, Name: name, Place: rest}, true
	}
	kind := KindRoot
	for _, p := range Prefixes {
		if rest, ok := strings.CutPrefix(line, p); ok {
			kind, line = KindWorkspace, strings.TrimSpace(rest)
			break
		}
	}
	if line == "" {
		return Line{}, false
	}
	return Line{Kind: kind, Path: line}, true
}

// Parse reads every line of a roots file, in order, paths as written: a
// caller that expands them in another environment (billet-agent, as the
// person) reads them this way.
func Parse(data []byte) []Line {
	var out []Line
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		if l, ok := ParseLine(sc.Text()); ok {
			out = append(out, l)
		}
	}
	return out
}

// Path is the roots file: $XDG_CONFIG_HOME/cast/roots, else
// $HOME/.config/cast/roots, as cast reads it.
func Path() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(base, tools.CastSettingsDir, "roots")
}

// Expand applies a leading ~ (as $HOME) and then $VAR expansion, and strips
// a trailing slash.
func Expand(s string) string {
	if strings.HasPrefix(s, "~") {
		s = filepath.Join(os.Getenv("HOME"), strings.TrimPrefix(s, "~"))
	}
	s = os.ExpandEnv(s)
	if s != "/" {
		s = strings.TrimRight(s, "/")
	}
	return s
}

// Roots is the roots file read on this machine, every path expanded and
// an existing folder.
type Roots struct {
	Roots      []string // folders whose folders are workspaces
	Workspaces []string // folders that are themselves workspaces, one per workspace line
	// Named is the workspaces the file's workspace lines write, in the
	// order their first line comes: each with its folders in file order
	// and its place.
	Named []Workspace
}

// Workspace is one workspace: its name, its folders (expanded, existing,
// in file order) and the place its specs and plans are published
// (owner/repo), empty when no plans line names it.
type Workspace struct {
	Name    string
	Folders []string
	Place   string
}

// Load reads Path(): each line's path expanded, one that is not a folder
// skipped. ErrNoRoots when the file is missing or no line names a folder.
func Load() (Roots, error) {
	data, err := os.ReadFile(Path())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Roots{}, ErrNoRoots
		}
		return Roots{}, err
	}
	var r Roots
	places := map[string]string{}
	for _, l := range Parse(data) {
		if l.Kind == KindPlans {
			if _, ok := places[l.Name]; !ok { // the first plans line of a name is its place
				places[l.Name] = l.Place
			}
			continue
		}
		p := Expand(l.Path)
		if fi, err := os.Stat(p); err != nil || !fi.IsDir() {
			continue
		}
		if l.Kind == KindWorkspace {
			r.Workspaces = append(r.Workspaces, p)
			r.Named = addFolder(r.Named, lineName(l, p), p)
		} else {
			r.Roots = append(r.Roots, p)
		}
	}
	for i := range r.Named {
		r.Named[i].Place = places[r.Named[i].Name]
	}
	if len(r.Roots)+len(r.Workspaces) == 0 {
		return r, ErrNoRoots
	}
	return r, nil
}

// lineName is the name of a workspace line whose expanded path is p: the
// one written, else p's base name.
func lineName(l Line, p string) string {
	if l.Name != "" {
		return l.Name
	}
	return filepath.Base(p)
}

// addFolder adds folder to the workspace named name in ws, which it makes
// at the end when there is none; a folder the workspace has is not added
// twice.
func addFolder(ws []Workspace, name, folder string) []Workspace {
	for i := range ws {
		if ws[i].Name != name {
			continue
		}
		for _, f := range ws[i].Folders {
			if f == folder {
				return ws
			}
		}
		ws[i].Folders = append(ws[i].Folders, folder)
		return ws
	}
	return append(ws, Workspace{Name: name, Folders: []string{folder}})
}

// named is the written workspaces: Named, or for a Roots made without it,
// one per folder of Workspaces by base name.
func (r Roots) named() []Workspace {
	if len(r.Named) > 0 || len(r.Workspaces) == 0 {
		return r.Named
	}
	var ws []Workspace
	for _, p := range r.Workspaces {
		ws = addFolder(ws, filepath.Base(p), p)
	}
	return ws
}

// Workspaces reads the roots file (Load) and lists every workspace: the
// written ones in file order, then each root's folders by name. A root's
// folder whose name a workspace before it has is one more folder of that
// workspace, as NameFor answers.
func Workspaces() ([]Workspace, error) {
	r, err := Load()
	if err != nil {
		return nil, err
	}
	var ws []Workspace
	for _, w := range r.named() {
		ws = append(ws, Workspace{Name: w.Name, Folders: append([]string(nil), w.Folders...), Place: w.Place})
	}
	for _, root := range r.Roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				ws = addFolder(ws, e.Name(), filepath.Join(root, e.Name()))
			}
		}
	}
	return ws, nil
}

// NameFor is the workspace holding dir (dir itself or a folder above it):
// the name of the workspace one of whose folders holds it, the deepest
// such folder winning (and of two the same, the first in the file), or
// else the name of the root's folder dir is in; false when none holds it.
// dir is taken as written and with its symlinks resolved, against each
// path as written and resolved.
func (r Roots) NameFor(dir string) (string, bool) {
	dirs := forms(dir)
	best, depth := "", -1
	for _, w := range r.named() { // a written workspace is the more specific claim
		for _, p := range w.Folders {
			fs := forms(p)
			if d := len(fs[len(fs)-1]); d > depth && holds(fs, dirs) {
				best, depth = w.Name, d
			}
		}
	}
	if depth >= 0 {
		return best, true
	}
	for _, root := range r.Roots {
		for _, d := range dirs {
			for _, f := range forms(root) {
				if rel, ok := strings.CutPrefix(d, f+string(os.PathSeparator)); ok && rel != "" {
					return strings.SplitN(rel, string(os.PathSeparator), 2)[0], true
				}
			}
		}
	}
	return "", false
}

// holds reports whether one of a folder's forms is, or is above, one of
// dir's.
func holds(folder, dirs []string) bool {
	for _, d := range dirs {
		for _, f := range folder {
			if d == f || strings.HasPrefix(d, f+string(os.PathSeparator)) {
				return true
			}
		}
	}
	return false
}

// forms is p cleaned, and also with its symlinks resolved when that
// differs.
func forms(p string) []string {
	p = filepath.Clean(p)
	if real, err := filepath.EvalSymlinks(p); err == nil && real != p {
		return []string{p, real}
	}
	return []string{p}
}

// DirFor is the folder of the workspace named name: the first folder of
// the written workspace of that name, else a root's folder of that name.
func (r Roots) DirFor(name string) (string, bool) {
	for _, w := range r.named() {
		if w.Name == name && len(w.Folders) > 0 {
			return w.Folders[0], true
		}
	}
	for _, root := range r.Roots {
		cand := filepath.Join(root, name)
		if fi, err := os.Stat(cand); err == nil && fi.IsDir() {
			return cand, true
		}
	}
	return "", false
}

// Folders is every workspace folder: each root's folders, then the
// workspace lines' folders.
func (r Roots) Folders() []string {
	var out []string
	for _, root := range r.Roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				out = append(out, filepath.Join(root, e.Name()))
			}
		}
	}
	return append(out, r.Workspaces...)
}
