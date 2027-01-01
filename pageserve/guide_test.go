package pageserve

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/subaud-tools/tools-common/guide"
	"github.com/subaud-tools/tools-common/localweb"
)

// Every serve answers GET /api/kit/guide with the Guide tab's data: the tool
// it serves first, and the other tools whose command is on PATH.
func TestServeAnswersTheGuide(t *testing.T) {
	was := guideInstalled
	guideInstalled = func(name string) bool { return name == "galley" }
	t.Cleanup(func() { guideInstalled = was })
	r := startRun(t, Options{})
	e, _ := LiveFor("cull").Running()
	resp := get(t, e, "/api/kit/guide")
	defer func() { _ = resp.Body.Close() }()
	var d guide.GuideData
	if err := json.NewDecoder(resp.Body).Decode(&d); err != nil || resp.StatusCode != 200 {
		t.Fatalf("%d %v", resp.StatusCode, err)
	}
	var names []string
	for _, x := range d.Tools {
		names = append(names, x.Name)
	}
	if d.Tool != "cull" || len(names) != 2 || names[0] != "galley" || names[1] != "cull" {
		t.Fatalf("tool %q, tools %v", d.Tool, names)
	}
	_ = Stop(context.Background(), LiveFor("cull"))
	wait(t, r)
}

// On a hosted machine (PAGE_PUBLIC_DOMAIN set) the guide answer names the
// machine's place, which the kit's bar draws as the workspace link and the
// diazo | cast | galley switch, with the ⌂ to the launcher at
// https://<ws>.<domain>/ only once billet names a list (PAGE_PUBLIC_TOOLS):
// before that, the workspace's own address still forwards to cast. On a
// device it has no place at all. It asks
// the handler a serve mounts at /api/kit/guide, for a serve of diazo.
func TestTheGuideNamesTheMachinesPlaceOnlyWhenHosted(t *testing.T) {
	was := guideInstalled
	guideInstalled = func(string) bool { return false }
	t.Cleanup(func() { guideInstalled = was })
	ask := func() map[string]json.RawMessage {
		t.Helper()
		rec := httptest.NewRecorder()
		guideHandler("diazo")(rec, httptest.NewRequest("GET", "/api/kit/guide", nil))
		var body map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != 200 {
			t.Fatalf("%d %v %s", rec.Code, err, rec.Body)
		}
		return body
	}

	t.Setenv(localweb.PublicDomainEnv, "")
	t.Setenv(localweb.PublicToolsEnv, "")
	if p, ok := ask()["place"]; ok {
		t.Fatalf("a device's guide has a place: %s", p)
	}

	t.Setenv(localweb.PublicDomainEnv, "luminarymeridian.billet.subaud.io")
	want := `{"workspace":"luminarymeridian","home":"https://billet.subaud.io/?w=luminarymeridian","tools":[{"name":"diazo","href":"https://diazo.luminarymeridian.billet.subaud.io/","current":true},{"name":"cast","href":"https://cast.luminarymeridian.billet.subaud.io/"},{"name":"galley","href":"https://galley.luminarymeridian.billet.subaud.io/"}]}`
	if got := string(ask()["place"]); got != want {
		t.Fatalf("place with no list\n got %s\nwant %s", got, want)
	}

	// A list setting, even naming a file not written yet, brings the ⌂.
	t.Setenv(localweb.PublicToolsEnv, filepath.Join(t.TempDir(), "tools.json"))
	want = want[:len(want)-1] + `,"launcher":{"href":"https://luminarymeridian.billet.subaud.io/"}}`
	if got := string(ask()["place"]); got != want {
		t.Fatalf("place with a list\n got %s\nwant %s", got, want)
	}
}

// On a person's own machine the place is the machine: its name, no billet home,
// the ⌂ to its own home page, and its tools in the file's order, whatever
// PAGE_PUBLIC_TOOLS says. With PAGE_PUBLIC_DOMAIN set too, the place is
// billet's.
func TestTheGuideNamesYourOwnMachine(t *testing.T) {
	ownMachine(t,
		localweb.MachineTool{Name: "cast", Origin: "https://mini.example.ts.net:8402"},
		localweb.MachineTool{Name: "diazo", Origin: "https://mini.example.ts.net:8401"})
	t.Setenv(localweb.PublicToolsEnv, listFile(t, `["muda"]`))
	b, err := json.Marshal(place("diazo"))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"workspace":"Court Mini","home":"","tools":[{"name":"cast","href":"https://mini.example.ts.net:8402/"},{"name":"diazo","href":"https://mini.example.ts.net:8401/","current":true}],"launcher":{"href":"https://mini.example.ts.net/"},"machine":true}`
	if string(b) != want {
		t.Fatalf("place\n got %s\nwant %s", b, want)
	}
	t.Setenv(localweb.PublicDomainEnv, "ws.billet.subaud.io")
	if p := place("diazo"); p == nil || p.Machine || p.Workspace != "ws" || p.Home != "https://billet.subaud.io/?w=ws" {
		t.Fatalf("with PAGE_PUBLIC_DOMAIN too: %+v, want billet's place", p)
	}
}

// A tool taken off the machine's home page is off every page's list too, but for the page
// of that tool itself: it names where it is. Its address stays.
func TestAHiddenToolIsOffTheList(t *testing.T) {
	ownMachine(t,
		localweb.MachineTool{Name: "diazo", Origin: "https://mini.example.ts.net:8401"},
		localweb.MachineTool{Name: "muda", Origin: "https://mini.example.ts.net:8406", Hidden: true})
	names := func(tool string) (got []string) {
		for _, t := range place(tool).Tools {
			got = append(got, t.Name)
		}
		return got
	}
	if got := names("diazo"); !slices.Equal(got, []string{"diazo"}) {
		t.Errorf("diazo's page lists %v, want diazo alone", got)
	}
	if got := names("muda"); !slices.Equal(got, []string{"diazo", "muda"}) {
		t.Errorf("muda's own page lists %v, want diazo and muda", got)
	}
	if got := localweb.PublicOrigin("muda"); got != "https://mini.example.ts.net:8406" {
		t.Errorf("muda's address is %q, want it kept", got)
	}
	if got, ok := localweb.PublicTool("https://mini.example.ts.net:8406/"); !ok || got != "muda" {
		t.Errorf("muda's page is taken as %q %v, want muda", got, ok)
	}
}

// switchOf is place(tool)'s switch on a hosted machine as name, name*, name
// (* on the current tool), with PAGE_PUBLIC_TOOLS set to tools.
func switchOf(t *testing.T, tool, tools string) string {
	t.Helper()
	t.Setenv(localweb.PublicDomainEnv, "ws.billet.subaud.io")
	t.Setenv(localweb.PublicToolsEnv, tools)
	p := place(tool)
	if p == nil {
		t.Fatal("no place on a hosted machine")
	}
	var names []string
	for _, x := range p.Tools {
		if x.Href != localweb.PublicOrigin(x.Name)+"/" {
			t.Errorf("%s: href %q", x.Name, x.Href)
		}
		if x.Current {
			x.Name += "*"
		}
		names = append(names, x.Name)
	}
	return strings.Join(names, ", ")
}

// listFile writes body to a list file and returns its path.
func listFile(t *testing.T, body string) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "tools.json")
	if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

// The file PAGE_PUBLIC_TOOLS names is the switch, in its order, with the
// page's own tool marked.
func TestTheSwitchIsTheListFile(t *testing.T) {
	if got := switchOf(t, "muda", listFile(t, `["diazo","muda","cast"]`)); got != "diazo, muda*, cast" {
		t.Fatalf("switch %s", got)
	}
}

// An unset setting, a missing file and a file that isn't a JSON array of
// names each give the switch diazo, cast, galley.
func TestTheSwitchFallsBackWithoutAList(t *testing.T) {
	for name, tools := range map[string]string{
		"unset":     "",
		"missing":   filepath.Join(t.TempDir(), "none.json"),
		"not array": listFile(t, `{"tools":["muda"]}`),
	} {
		if got := switchOf(t, "galley", tools); got != "diazo, cast, galley*" {
			t.Errorf("%s: switch %s", name, got)
		}
	}
}
