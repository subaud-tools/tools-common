// Package castroots reads cast's roots file (~/.config/cast/roots, or
// $XDG_CONFIG_HOME/cast/roots), which names the folders cast, billet and
// the workspace package know as workspaces. Each line is one of:
//
//   - a bare path: a root, whose every folder is a workspace named by its
//     base name;
//   - workspace:<path>: the folder itself is a workspace, named by its base
//     name. A line written with the older word before the colon is read the
//     same, so cast can find it and rewrite it as workspace:.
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
)

// Prefixes are the line prefixes that name one workspace folder: workspace:
// first, then the older word, still read so a roots file written before can
// be rewritten.
var Prefixes = []string{"workspace:", "project:"}

// Line is one roots line as written: Path is not expanded.
type Line struct {
	Kind Kind
	Path string
}

// ParseLine reads one line of the roots file; false for a blank line, a
// comment, or a prefix with no path after it.
func ParseLine(line string) (Line, bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return Line{}, false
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
	Workspaces []string // folders that are themselves workspaces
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
	for _, l := range Parse(data) {
		p := Expand(l.Path)
		if fi, err := os.Stat(p); err != nil || !fi.IsDir() {
			continue
		}
		if l.Kind == KindWorkspace {
			r.Workspaces = append(r.Workspaces, p)
		} else {
			r.Roots = append(r.Roots, p)
		}
	}
	if len(r.Roots)+len(r.Workspaces) == 0 {
		return r, ErrNoRoots
	}
	return r, nil
}

// NameFor is the workspace holding dir (dir itself or a folder above it):
// a workspace line's base name, which wins, or the name of the root's
// folder dir is in; false when none holds it. dir is taken as written and
// with its symlinks resolved, against each path as written and resolved.
func (r Roots) NameFor(dir string) (string, bool) {
	dirs := forms(dir)
	for _, p := range r.Workspaces { // a named workspace is the more specific claim
		for _, d := range dirs {
			for _, f := range forms(p) {
				if d == f || strings.HasPrefix(d, f+string(os.PathSeparator)) {
					return filepath.Base(p), true
				}
			}
		}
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

// forms is p cleaned, and also with its symlinks resolved when that
// differs.
func forms(p string) []string {
	p = filepath.Clean(p)
	if real, err := filepath.EvalSymlinks(p); err == nil && real != p {
		return []string{p, real}
	}
	return []string{p}
}

// DirFor is the folder of the workspace named name: a workspace line's
// folder with that base name, else a root's folder of that name.
func (r Roots) DirFor(name string) (string, bool) {
	for _, p := range r.Workspaces {
		if filepath.Base(p) == name {
			return p, true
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
