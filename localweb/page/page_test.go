package page

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/subaud-tools/tools-common/localweb"
)

// manifest is every file the kit ships; each task that adds an asset adds it here.
var manifest = []string{"kit.css", "kit.js", "kit.d.ts", "boot.js", "theme.js", "keys.js", "api.js", "live.js", "dom.js", "selection.js", "sheet.js", "asks.js", "vault.js", "share.js", "share.css", "msgstate.js", "tip.js", "frame.js", "index.js", "thread.js", "track.js", "tiles.js", "wizard.js", "drafts.js", "elsewhere.js", "frontpage.js", "tabs.js", "draftlist.js", "remembered.js", "prose.js", "decision.js", "record.js", "tour.js", "spotlight.js", "guide.js", "mockup.js", "guide/index.html", "layout/index.html", "vendor/marked.esm.js", "vendor/LICENSE.marked"}

func TestFSEmbedsAssets(t *testing.T) {
	for _, name := range manifest {
		if _, err := fs.ReadFile(FS(), name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// markedVersion is the marked the kit vendors under assets/vendor/: the one
// diazo's web/package.json names, so diazo's page renders the same on the kit.
const markedVersion = "18.1.1"

func TestVendoredMarkedVersion(t *testing.T) {
	b, err := fs.ReadFile(FS(), "vendor/marked.esm.js")
	if err != nil {
		t.Fatal(err)
	}
	if want := " * marked v" + markedVersion + " - a markdown parser\n"; !strings.Contains(string(b), want) {
		t.Errorf("vendor/marked.esm.js is not marked %s (want the header line %q)", markedVersion, want)
	}
	// A tool's release writes its third-party notices from this list.
	list, err := os.ReadFile("../../third-party.json")
	if err != nil {
		t.Fatal(err)
	}
	if want := `"name": "marked", "version": "` + markedVersion + `"`; !strings.Contains(string(list), want) {
		t.Errorf("third-party.json doesn't name marked %s (want %s)", markedVersion, want)
	}
}

func get(t *testing.T, url string) (int, string, string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Header.Get("Content-Type")
}

func toolFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":  {Data: []byte("page")},
		"_kit/kit.js": {Data: []byte("evil")},
	}
}

func TestWithOverlay(t *testing.T) {
	srv := httptest.NewServer(http.FileServerFS(With(toolFS())))
	defer srv.Close()

	if code, body, _ := get(t, srv.URL+"/index.html"); code != 200 || body != "page" {
		t.Errorf("index: %d %q", code, body)
	}
	want, _ := fs.ReadFile(FS(), "kit.js")
	if code, body, _ := get(t, srv.URL+"/_kit/kit.js"); code != 200 || body != string(want) {
		t.Errorf("kit.js: %d %q, want the embedded file", code, body)
	}
	if code, _, _ := get(t, srv.URL+"/_kit/nope.js"); code != 404 {
		t.Errorf("missing kit file: %d, want 404", code)
	}
}

func TestWithNilTool(t *testing.T) {
	srv := httptest.NewServer(http.FileServerFS(With(nil)))
	defer srv.Close()
	if code, _, _ := get(t, srv.URL+"/_kit/kit.css"); code != 200 {
		t.Errorf("kit.css: %d", code)
	}
	// (not /index.html: FileServer redirects that to /, a real kit-only directory)
	if code, _, _ := get(t, srv.URL+"/app.js"); code != 404 {
		t.Errorf("tool file with nil tool: %d, want 404", code)
	}
}

func TestWithReadDir(t *testing.T) {
	root, err := fs.ReadDir(With(toolFS()), ".")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range root {
		names = append(names, e.Name())
		if e.Name() == Prefix && !e.IsDir() {
			t.Errorf("%s is not a dir", Prefix)
		}
	}
	if len(names) != 2 || names[0] != Prefix || names[1] != "index.html" {
		t.Errorf("root entries = %v, want [_kit index.html]", names)
	}
	kitDir, err := fs.ReadDir(With(toolFS()), Prefix)
	if err != nil {
		t.Fatal(err)
	}
	direct, _ := fs.ReadDir(FS(), ".")
	if len(kitDir) != len(direct) {
		t.Fatalf("_kit has %d entries, FS has %d", len(kitDir), len(direct))
	}
	for i := range direct {
		if kitDir[i].Name() != direct[i].Name() {
			t.Errorf("entry %d: %s vs %s", i, kitDir[i].Name(), direct[i].Name())
		}
	}
}

func TestServedThroughLocalweb(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	s, err := localweb.Start(ctx, localweb.Config{Tool: "pagetest", Assets: With(toolFS())})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = s.Wait() })

	for path, ct := range map[string]string{
		"/_kit/kit.js":  "text/javascript; charset=utf-8",
		"/_kit/kit.css": "text/css; charset=utf-8",
	} {
		code, _, got := get(t, "http://"+s.Addr()+path)
		if code != 200 || got != ct {
			t.Errorf("%s: %d %q, want 200 %q", path, code, got, ct)
		}
	}
}

func TestWithIsAValidFS(t *testing.T) {
	kitFiles, _ := fs.ReadDir(FS(), ".")
	var want []string
	for _, e := range kitFiles {
		want = append(want, Prefix+"/"+e.Name())
	}
	if err := fstest.TestFS(With(fstest.MapFS{"index.html": {Data: []byte("page")}}), append(want, "index.html")...); err != nil {
		t.Errorf("With(tool): %v", err)
	}
	if err := fstest.TestFS(With(nil), want...); err != nil {
		t.Errorf("With(nil): %v", err)
	}
	if info, err := fs.Stat(With(nil), Prefix); err != nil || info.Name() != Prefix || !info.IsDir() {
		t.Errorf("Stat(_kit) = %v, %v; want a dir named %s", info, err, Prefix)
	}
}

func TestWithSurfacesToolReadDirErrors(t *testing.T) {
	if _, err := fs.ReadDir(With(brokenFS{}), "."); err == nil {
		t.Error("a tool ReadDir error was swallowed")
	}
}

type brokenFS struct{}

func (brokenFS) Open(string) (fs.File, error) { return nil, fs.ErrPermission }

// The mockup starter is served with the kit at /_kit/layout/, drawn with the
// kit's own stylesheet and classes, each place labelled.
func TestLayoutStarterServed(t *testing.T) {
	srv := httptest.NewServer(http.FileServerFS(With(nil)))
	defer srv.Close()
	code, body, ctype := get(t, srv.URL+"/_kit/layout/")
	if code != 200 || !strings.HasPrefix(ctype, "text/html") {
		t.Fatalf("/_kit/layout/: %d %s", code, ctype)
	}
	for _, want := range []string{`href="/_kit/kit.css"`, `class="kit-app`, `class="kit-band`, `kit-band-line`, `kit-band-under`, `kit-left-col`, `kit-mid`, `kit-right-col`, `kit-card`, "Front page", "Item page"} {
		if !strings.Contains(body, want) {
			t.Errorf("the starter has no %s", want)
		}
	}
}

// The starter's ?page=walk is a walkthrough: its steps are sections the kit's
// mockup.js shows one at a time, each with its title, and presses that jump.
func TestLayoutStarterWalk(t *testing.T) {
	srv := httptest.NewServer(http.FileServerFS(With(nil)))
	defer srv.Close()
	code, body, _ := get(t, srv.URL+"/_kit/layout/?page=walk")
	if code != 200 {
		t.Fatalf("/_kit/layout/?page=walk: %d", code)
	}
	for _, want := range []string{`src="/_kit/mockup.js"`, `?page=walk`, `data-where=`, `data-say=`} {
		if !strings.Contains(body, want) {
			t.Errorf("the walk page has no %s", want)
		}
	}
	page := starterPage(t, body, "walk")
	steps := regexp.MustCompile(`<section data-step="([a-z-]+)" data-title="[^"]+"`).FindAllStringSubmatch(page, -1)
	if len(steps) != 3 {
		t.Fatalf("the walk page has %d titled steps, want 3", len(steps))
	}
	for _, m := range regexp.MustCompile(`data-go="([a-z-]+)"`).FindAllStringSubmatch(page, -1) {
		if !strings.Contains(page, `data-step="`+m[1]+`"`) {
			t.Errorf("data-go=%q names no step", m[1])
		}
	}
}

// starterPage is one page of the starter: its div from id="name" to the
// </div> that closes it at the start of a line, the comments taken out.
func starterPage(t *testing.T, body, name string) string {
	t.Helper()
	m := regexp.MustCompile(`(?s)<div[^>]* id="` + name + `".*?\n</div>\n`).FindString(body)
	if m == "" {
		t.Fatalf("the starter has no page %s", name)
	}
	return regexp.MustCompile(`(?s)<!--.*?-->`).ReplaceAllString(m, "")
}

// The starter's ?page=wizard is the kit wizard as a three-step walkthrough:
// each step the band with "step N of 3" and the track, and one card holding
// the step's label, the question, the why, choice tiles or a body (a copy
// box), and the foot; its presses go to the steps they name.
func TestLayoutStarterWizard(t *testing.T) {
	srv := httptest.NewServer(http.FileServerFS(With(nil)))
	defer srv.Close()
	code, body, _ := get(t, srv.URL+"/_kit/layout/?page=wizard")
	if code != 200 {
		t.Fatalf("/_kit/layout/?page=wizard: %d", code)
	}
	if !strings.Contains(body, `location.search = '?page=wizard'`) {
		t.Error("the other pages' bars do not go to the wizard page")
	}
	page := starterPage(t, body, "wizard")
	steps := regexp.MustCompile(`<section data-step="([a-z-]+)" data-title="[^"]+"`).FindAllStringSubmatch(page, -1)
	if len(steps) != 3 {
		t.Fatalf("the wizard page has %d titled steps, want 3", len(steps))
	}
	for i := 1; i <= 3; i++ {
		if !strings.Contains(page, fmt.Sprintf(`<span class="kit-meta">step %d of 3</span>`, i)) {
			t.Errorf("no step %d of 3 beside the title", i)
		}
	}
	for _, want := range []string{`class="kit-card kit-wiz"`, `class="kit-wiz-step"`, `class="kit-wiz-q`, `class="kit-wiz-why`, `class="kit-wiz-body"`, `class="kit-wiz-foot"`, `class="kit-wiz-hint`,
		`class="kit-choices" role="radiogroup"`, `class="kit-choices" role="group"`, `role="radio" aria-checked=`, `role="checkbox" aria-checked="true"`, `class="kit-choice on"`,
		`class="kit-copy"`, `class="kit-btn fill"`, `aria-current="step"`, `class="kit-stage done plain"`, ">Cancel<", ">Back<", ">Skip<"} {
		if !strings.Contains(page, want) {
			t.Errorf("the wizard page has no %s", want)
		}
	}
	for _, m := range regexp.MustCompile(`data-go="([a-z-]+)"`).FindAllStringSubmatch(page, -1) {
		if !strings.Contains(page, `data-step="`+m[1]+`"`) {
			t.Errorf("data-go=%q names no step", m[1])
		}
	}
}

// mockup.js loads nothing from the kit, so it carries its own copy of
// frame.js's KIT_WIDTHS: the two must say the same widths.
func TestMockupWidthsMatchFrame(t *testing.T) {
	widths := func(name string) []string {
		src := read(t, name)
		var out []string
		for _, key := range []string{"oneAtATime", "twoColumns"} {
			m := regexp.MustCompile(key + `: (\d+)`).FindStringSubmatch(src)
			if m == nil {
				t.Fatalf("%s has no %s width", name, key)
			}
			out = append(out, m[1])
		}
		return out
	}
	frame, mockup := widths("frame.js"), widths("mockup.js")
	if strings.Join(frame, " ") != strings.Join(mockup, " ") {
		t.Errorf("mockup.js widths %v, frame.js KIT_WIDTHS %v", mockup, frame)
	}
}
