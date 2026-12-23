package setupbundle_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/subaud-tools/tools-common/guide"
	"github.com/subaud-tools/tools-common/setupbundle"
)

var (
	manifest = []byte("schema = 2\n\n[packages.integration]\n")
	files    = map[string][]byte{
		"zsh/cast.zsh":                    []byte("cast() { command cast \"$@\"; }\n"),
		"skills/cast/SKILL.md":            []byte("---\nname: cast\ndescription: the cast skill\n---\nbody\n"),
		"skills/cast/references/hooks.md": []byte("# hooks\n"),
	}
)

// withFamily is files plus the family skills every bundle carries.
func withFamily(t *testing.T, files map[string][]byte) map[string][]byte {
	t.Helper()
	want := maps.Clone(files)
	family, err := guide.Skills()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range family {
		want[setupbundle.FamilySkillPath(s.Name)] = s.Body
	}
	return want
}

func fixture() fstest.MapFS {
	m := fstest.MapFS{}
	for name, body := range files {
		m[name] = &fstest.MapFile{Data: body, Mode: 0o644}
	}
	return m
}

func TestBuildThenReadKeepsIdentityAndFiles(t *testing.T) {
	data, err := setupbundle.Build("cast", "1.2.3", manifest, fixture())
	if err != nil {
		t.Fatal(err)
	}
	b, err := setupbundle.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	if b.Tool != "cast" || b.Version != "1.2.3" {
		t.Errorf("identity = %q %q, want cast 1.2.3", b.Tool, b.Version)
	}
	if !bytes.Equal(b.Manifest, manifest) {
		t.Errorf("manifest = %q, want %q", b.Manifest, manifest)
	}
	want := withFamily(t, files)
	if !maps.EqualFunc(b.Files, want, bytes.Equal) {
		t.Errorf("files = %q, want %q", b.Files, want)
	}
}

// Every tool's bundle carries the family skills; a tool file at one of
// their paths is refused rather than shadowing it.
func TestBuildRefusesAToolFileAtAFamilySkillsPath(t *testing.T) {
	m := fixture()
	m["skills/using-the-tools/SKILL.md"] = &fstest.MapFile{Data: []byte("mine"), Mode: 0o644}
	if _, err := setupbundle.Build("cast", "1.2.3", manifest, m); err == nil || !strings.Contains(err.Error(), "skills/using-the-tools/SKILL.md") {
		t.Fatalf("got %v", err)
	}
}

func TestBuildIsDeterministic(t *testing.T) {
	a, err := setupbundle.Build("cast", "1.2.3", manifest, fixture())
	if err != nil {
		t.Fatal(err)
	}
	b, err := setupbundle.Build("cast", "1.2.3", manifest, fixture())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Error("two builds of the same input differ")
	}
}

// entry is one archive member for a hand-made bundle.
type entry struct {
	name, body, link string
	typ              byte
}

func archive(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, e := range entries {
		typ := e.typ
		if typ == 0 {
			typ = tar.TypeReg
		}
		h := &tar.Header{Name: e.name, Typeflag: typ, Linkname: e.link, Mode: 0o644, Size: int64(len(e.body))}
		if typ != tar.TypeReg {
			h.Size = 0
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(e.body)[:h.Size]); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const meta = `{"format":1,"tool":"cast","version":"1.2.3"}`

func TestFormat3Refused(t *testing.T) {
	ok := archive(t, entry{name: "setup.json", body: meta}, entry{name: "setup.toml", body: string(manifest)})
	if _, err := setupbundle.Read(ok); err != nil {
		t.Fatalf("Read refused format 1: %v", err)
	}
	data := archive(t,
		entry{name: "setup.json", body: `{"format":3,"tool":"cast","version":"1.2.3"}`},
		entry{name: "setup.toml", body: string(manifest)},
	)
	want := "setup bundle: setup.json format 3 is not supported (want 1 or 2)"
	if _, err := setupbundle.Read(data); err == nil || err.Error() != want {
		t.Errorf("got %v, want %s", err, want)
	}
}

func TestReadRejectsSourceOutsideBundle(t *testing.T) {
	ok := archive(t,
		entry{name: "setup.json", body: meta},
		entry{name: "setup.toml", body: string(manifest)},
		entry{name: "files/zsh/cast.zsh", body: "x"},
	)
	if _, err := setupbundle.Read(ok); err != nil {
		t.Fatalf("Read refused a regular file under files/: %v", err)
	}
	for name, e := range map[string]entry{
		"path escaping files/": {name: "files/../../.zshrc", body: "x"},
		"symlink out":          {name: "files/zsh/cast.zsh", typ: tar.TypeSymlink, link: "/etc/passwd"},
	} {
		t.Run(name, func(t *testing.T) {
			data := archive(t,
				entry{name: "setup.json", body: meta},
				entry{name: "setup.toml", body: string(manifest)},
				e,
			)
			if _, err := setupbundle.Read(data); err == nil {
				t.Errorf("Read accepted %s", e.name)
			}
		})
	}
}

// A bundle with no plugin is what every released kempt reads, so its bytes
// are spelled out here: format 1, no plugin key, the members in this order
// with these headers.
func TestBuildWithoutAPluginIsUnchanged(t *testing.T) {
	var want bytes.Buffer
	zw := gzip.NewWriter(&want)
	tw := tar.NewWriter(zw)
	add := func(name string, body []byte) {
		h := &tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body)), ModTime: time.Unix(0, 0), Format: tar.FormatPAX}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	add("setup.json", []byte(meta))
	add("setup.toml", manifest)
	for _, p := range slices.Sorted(maps.Keys(files)) {
		add("files/"+p, files[p])
	}
	family, err := guide.Skills()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range family {
		add("files/"+setupbundle.FamilySkillPath(s.Name), s.Body)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	built, err := setupbundle.Build("cast", "1.2.3", manifest, fixture())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(built, want.Bytes()) {
		t.Error("Build's bytes changed")
	}
	fromSource, err := setupbundle.BuildSource("cast", "1.2.3", setupbundle.Source{Manifest: manifest, Files: fixture()})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fromSource, want.Bytes()) {
		t.Error("BuildSource's bytes with no plugin differ from Build's")
	}
}

var pluginFiles = map[string][]byte{
	".claude-plugin/plugin.json": []byte("{\"name\": \"cast\"}\n"),
	".mcp.json":                  []byte("{}\n"),
	"skills/cast/SKILL.md":       []byte("---\nname: cast\n---\n"),
}

// withPlugin is the fixture's source with a plugin holding pluginFiles.
func withPlugin() setupbundle.Source {
	m := fstest.MapFS{}
	for name, body := range pluginFiles {
		m[name] = &fstest.MapFile{Data: body, Mode: 0o644}
	}
	return setupbundle.Source{Manifest: manifest, Files: fixture(), Plugin: &setupbundle.Plugin{
		Published: "cast@subaud-tools", PiChannel: "shared", Codex: true, Files: m,
	}}
}

func TestBuildAndReadAPlugin(t *testing.T) {
	data, err := setupbundle.BuildSource("cast", "1.2.3", withPlugin())
	if err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(zr)
	if _, err := tr.Next(); err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	if _, err := got.ReadFrom(tr); err != nil {
		t.Fatal(err)
	}
	if want := `{"format":2,"tool":"cast","version":"1.2.3","plugin":{"published":"cast@subaud-tools","pi_channel":"shared","codex":true}}`; got.String() != want {
		t.Errorf("setup.json = %s, want %s", &got, want)
	}

	b, err := setupbundle.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	if want := withFamily(t, files); !maps.EqualFunc(b.Files, want, bytes.Equal) {
		t.Errorf("files = %q, want %q", b.Files, want)
	}
	p := b.Plugin
	if p == nil {
		t.Fatal("no plugin read")
	}
	if p.Published != "cast@subaud-tools" || p.PiChannel != "shared" || !p.Codex {
		t.Errorf("plugin = %+v", p)
	}
	read := map[string][]byte{}
	err = fs.WalkDir(p.Files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		read[name], err = fs.ReadFile(p.Files, name)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if !maps.EqualFunc(read, pluginFiles, bytes.Equal) {
		t.Errorf("plugin files = %q, want %q", read, pluginFiles)
	}

	s := withPlugin()
	s.Files = fstest.MapFS{"plugin/x": &fstest.MapFile{Data: []byte("x"), Mode: 0o644}}
	if _, err := setupbundle.BuildSource("cast", "1.2.3", s); err == nil || !strings.Contains(err.Error(), "plugin/x") {
		t.Errorf("a tool file under plugin/: got %v", err)
	}
}

func TestPluginNeedsAManifest(t *testing.T) {
	s := withPlugin()
	s.Plugin.Files = fstest.MapFS{".mcp.json": &fstest.MapFile{Data: []byte("{}"), Mode: 0o644}}
	if _, err := setupbundle.BuildSource("cast", "1.2.3", s); err == nil || !strings.Contains(err.Error(), ".claude-plugin/plugin.json") {
		t.Errorf("got %v", err)
	}
}

func TestUnknownPiChannelRefused(t *testing.T) {
	for _, ok := range []string{"", "shared", "own"} {
		s := withPlugin()
		s.Plugin.PiChannel = ok
		if _, err := setupbundle.BuildSource("cast", "1.2.3", s); err != nil {
			t.Errorf("pi channel %q: %v", ok, err)
		}
	}
	s := withPlugin()
	s.Plugin.PiChannel = "both"
	if _, err := setupbundle.BuildSource("cast", "1.2.3", s); err == nil || !strings.Contains(err.Error(), `"both"`) {
		t.Errorf("got %v", err)
	}
}
