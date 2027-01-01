package pageserve

import (
	"testing"

	"github.com/subaud-tools/tools-common/localweb"
)

// ownMachine makes the test's machine a person's own, with tools' origins in
// machine.json, in a config folder of the test's own.
func ownMachine(t *testing.T, tools ...localweb.MachineTool) {
	t.Helper()
	t.Setenv(localweb.PublicDomainEnv, "")
	t.Setenv("SUBAUD_HOME", t.TempDir())
	if err := localweb.WriteMachine(localweb.Machine{V: 1, Name: "Court Mini", Home: "https://mini.example.ts.net", Tools: tools}); err != nil {
		t.Fatal(err)
	}
}

// On a person's own machine a public link carries no token: the program in
// front of the tools signs the device in. On billet and on a plain device the
// link is as it was.
func TestPageURLDropsTheTokenOnlyOnYourOwnMachine(t *testing.T) {
	const at = "http://127.0.0.1:38971"
	ownMachine(t, localweb.MachineTool{Name: "galley", Origin: "https://mini.example.ts.net:8403"})
	for in, want := range map[string]string{
		"/?t=tok":                      "/",
		"/api/docs/a%2Fb/?t=tok":       "/api/docs/a%2Fb/",
		"/?b=2&t=tok&a=x%20y+z#layers": "/?b=2&a=x%20y+z#layers",
		"/?tab=1&t=tok":                "/?tab=1",
		"/?%74=tok&f=1":                "/?f=1",
		"/#a?t=kept":                   "/#a?t=kept",
		"/plan":                        "/plan",
	} {
		if got := PageURL("galley", at+in); got != "https://mini.example.ts.net:8403"+want {
			t.Errorf("own machine: PageURL(%q) = %q, want the path %q", in, got, want)
		}
	}
	// A tool the machine doesn't serve keeps its loopback page, which needs
	// its token.
	if got := PageURL("muda", at+"/?t=tok"); got != at+"/?t=tok" {
		t.Errorf("an unlisted tool: %q", got)
	}

	t.Setenv(localweb.PublicDomainEnv, "ws.example.com")
	if got := PageURL("galley", at+"/?b=2&t=tok"); got != "https://galley.ws.example.com/?b=2&t=tok" {
		t.Errorf("billet: %q", got)
	}
	t.Setenv(localweb.PublicDomainEnv, "")
	if err := localweb.RemoveMachine(); err != nil {
		t.Fatal(err)
	}
	if got := PageURL("galley", at+"/?b=2&t=tok"); got != at+"/?b=2&t=tok" {
		t.Errorf("a plain device: %q", got)
	}
}

// The entry a serve writes names the machine's address, with no token in the
// link and its loopback server in local.
func TestTheEntryOnYourOwnMachine(t *testing.T) {
	ownMachine(t, localweb.MachineTool{Name: "cull", Origin: "https://mini.example.ts.net:8404"})
	startRun(t, Options{})
	e, err := LiveFor("cull").Running()
	if err != nil {
		t.Fatal(err)
	}
	if e.Base != "https://mini.example.ts.net:8404" || e.URL != "https://mini.example.ts.net:8404/" {
		t.Errorf("base %q, url %q", e.Base, e.URL)
	}
	if !loopback.MatchString(e.Local) || e.Token == "" {
		t.Errorf("local %q, token set %v: callers on the machine need both", e.Local, e.Token != "")
	}
}
