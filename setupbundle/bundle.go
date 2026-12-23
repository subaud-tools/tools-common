// Package setupbundle builds and reads a tool release's setup bundle, the
// <tool>_setup.tar.gz published beside its binaries: setup.json (format,
// tool, version), setup.toml (the declarative integration fragment, kept as
// bytes) and the regular files it references under files/. A bundle may also
// carry the tool's Claude Code plugin, under files/plugin/, with a plugin
// object in setup.json. The bundle's format is its own, independent of the
// manifest schema setup.toml uses: 1 without a plugin, 2 with one.
package setupbundle

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"testing/fstest"
	"time"

	"github.com/subaud-tools/tools-common/guide"
)

const (
	format       = 1 // the setup.json format of a bundle with no plugin
	pluginFormat = 2 // and of one with a plugin
	metaName     = "setup.json"
	manifestName = "setup.toml"
	filesDir     = "files/"
	// pluginDir is under files/, not beside it: a reader of format 1 refuses
	// any other member before it looks at the format, and would then blame
	// the path instead of saying the format isn't supported.
	pluginDir      = "plugin/"
	pluginManifest = ".claude-plugin/plugin.json"
)

// Bundle is a read bundle: Files maps each path relative to files/ to its
// bytes. Plugin is nil when the bundle carries none; its files are in
// Plugin.Files only.
type Bundle struct {
	Tool     string
	Version  string
	Manifest []byte
	Files    map[string][]byte
	Plugin   *Plugin
}

// Plugin is a tool's Claude Code plugin in its bundle, and what the other
// agents get of it.
type Plugin struct {
	// Published names the same plugin in a marketplace
	// ("diazo@subaud-tools"); empty when there is none.
	Published string
	// PiChannel is how pi runs the plugin's channel: "shared", "own" (one
	// per session), or empty when pi doesn't get it.
	PiChannel string
	// Codex says whether Codex gets the plugin's skills.
	Codex bool
	// Files is rooted at the plugin's folder and holds
	// .claude-plugin/plugin.json.
	Files fs.FS
}

// check refuses a plugin with no manifest or an unknown PiChannel.
func (p *Plugin) check() error {
	switch p.PiChannel {
	case "", "shared", "own":
	default:
		return fmt.Errorf("setup bundle: plugin pi channel %q is not shared or own", p.PiChannel)
	}
	if p.Files == nil {
		return fmt.Errorf("setup bundle: the plugin has no %s", pluginManifest)
	}
	if _, err := fs.Stat(p.Files, pluginManifest); err != nil {
		return fmt.Errorf("setup bundle: the plugin has no %s: %w", pluginManifest, err)
	}
	return nil
}

type meta struct {
	Format  int         `json:"format"`
	Tool    string      `json:"tool"`
	Version string      `json:"version"`
	Plugin  *pluginMeta `json:"plugin,omitempty"`
}

type pluginMeta struct {
	Published string `json:"published,omitempty"`
	PiChannel string `json:"pi_channel,omitempty"`
	Codex     bool   `json:"codex"`
}

// Build returns the gzipped tar of a bundle for tool at version, with
// manifest as setup.toml, every regular file of files (rooted at what
// becomes files/), and the family skills rendered from the guide, at
// files/skills/<name>/SKILL.md, so every tool's release carries them. A
// tool file at one of those paths is refused. The manifest is left as it
// is: a setup.toml that installs the family skills is the tool's to write.
// The same input always gives the same bytes.
func Build(tool, version string, manifest []byte, files fs.FS) ([]byte, error) {
	return BuildSource(tool, version, Source{Manifest: manifest, Files: files})
}

// BuildSource is Build for a Source, which may have a plugin. With one, the
// bundle is format 2 and carries the plugin's files at files/plugin/; a tool
// file already there is refused, and so is a plugin with no
// .claude-plugin/plugin.json or an unknown PiChannel. Without one it returns
// exactly what Build does.
func BuildSource(tool, version string, s Source) ([]byte, error) {
	setup := meta{Format: format, Tool: tool, Version: version}
	if p := s.Plugin; p != nil {
		if err := p.check(); err != nil {
			return nil, err
		}
		setup.Format = pluginFormat
		setup.Plugin = &pluginMeta{Published: p.Published, PiChannel: p.PiChannel, Codex: p.Codex}
	}
	files := s.Files
	if files == nil {
		// A zero embed.FS has an empty root; no fallback filesystem is consulted.
		files = embed.FS{}
	}
	m, err := json.Marshal(setup)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	add := func(name string, body []byte) error {
		h := &tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body)), ModTime: time.Unix(0, 0), Format: tar.FormatPAX}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		_, err := tw.Write(body)
		return err
	}
	if err := add(metaName, m); err != nil {
		return nil, err
	}
	if err := add(manifestName, s.Manifest); err != nil {
		return nil, err
	}
	family, err := guide.Skills()
	if err != nil {
		return nil, err
	}
	reserved := map[string]bool{}
	for _, f := range family {
		reserved[FamilySkillPath(f.Name)] = true
	}
	// addAll adds every regular file of fsys under dir, once allow lets it.
	addAll := func(fsys fs.FS, dir string, allow func(p string) error) error {
		return fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("setup bundle: %s is not a regular file", p)
			}
			if err := allow(p); err != nil {
				return err
			}
			body, err := fs.ReadFile(fsys, p)
			if err != nil {
				return err
			}
			return add(dir+p, body)
		})
	}
	err = addAll(files, filesDir, func(p string) error {
		if reserved[p] {
			return fmt.Errorf("setup bundle: %s is a family skill's path; the bundle adds it", p)
		}
		if s.Plugin != nil && strings.HasPrefix(p+"/", pluginDir) {
			return fmt.Errorf("setup bundle: %s is in the plugin's folder; the bundle adds the plugin", p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, f := range family {
		if err := add(filesDir+FamilySkillPath(f.Name), f.Body); err != nil {
			return nil, err
		}
	}
	if s.Plugin != nil {
		if err := addAll(s.Plugin.Files, filesDir+pluginDir, func(string) error { return nil }); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// FamilySkillPath is where a family skill sits in a bundle, relative to
// files/: skills/<name>/SKILL.md.
func FamilySkillPath(name string) string { return "skills/" + name + "/SKILL.md" }

// Read validates and reads a bundle. It refuses a setup.json format other
// than 1 and 2, and any member other than setup.json, setup.toml and regular
// files whose paths stay beneath files/ (so never a symlink). A format 2
// bundle must hold a plugin BuildSource would accept.
func Read(data []byte) (*Bundle, error) {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("setup bundle: %w", err)
	}
	tr := tar.NewReader(zr)
	b := &Bundle{Files: map[string][]byte{}}
	var m meta
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("setup bundle: %w", err)
		}
		if h.Typeflag != tar.TypeReg {
			return nil, fmt.Errorf("setup bundle: %s is not a regular file", h.Name)
		}
		body, err := io.ReadAll(tr)
		if err != nil {
			return nil, fmt.Errorf("setup bundle: %w", err)
		}
		switch rel, inFiles := strings.CutPrefix(h.Name, filesDir); {
		case h.Name == metaName:
			if err := json.Unmarshal(body, &m); err != nil {
				return nil, fmt.Errorf("setup bundle: %s: %w", metaName, err)
			}
		case h.Name == manifestName:
			b.Manifest = body
		case inFiles && fs.ValidPath(rel) && rel != ".":
			b.Files[rel] = body
		default:
			return nil, fmt.Errorf("setup bundle: %s is outside files/", h.Name)
		}
	}
	switch m.Format {
	case format:
	case pluginFormat:
		if m.Plugin == nil {
			return nil, fmt.Errorf("setup bundle: %s format %d has no plugin", metaName, m.Format)
		}
		files := fstest.MapFS{}
		for p, body := range b.Files {
			if rel, ok := strings.CutPrefix(p, pluginDir); ok {
				files[rel] = &fstest.MapFile{Data: body, Mode: 0o644}
				delete(b.Files, p)
			}
		}
		b.Plugin = &Plugin{Published: m.Plugin.Published, PiChannel: m.Plugin.PiChannel, Codex: m.Plugin.Codex, Files: files}
		if err := b.Plugin.check(); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("setup bundle: %s format %d is not supported (want %d or %d)", metaName, m.Format, format, pluginFormat)
	}
	b.Tool, b.Version = m.Tool, m.Version
	return b, nil
}
