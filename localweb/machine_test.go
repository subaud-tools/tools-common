package localweb

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// courtMini is machine.json as billet writes it on a person's own machine.
const courtMini = `{
  "v": 1,
  "name": "Court Mini",
  "home": "https://court-mini.tail1234.ts.net",
  "tools": [
    {"name": "diazo", "origin": "https://court-mini.tail1234.ts.net:8401"},
    {"name": "cast", "origin": "https://court-mini.tail1234.ts.net:8402"}
  ],
  "designs": ["https://court-mini.tail1234.ts.net:8421"]
}`

// machineFile puts body in machine.json in a config folder of the test's own,
// with no PAGE_PUBLIC_DOMAIN.
func machineFile(t *testing.T, body string) {
	t.Helper()
	t.Setenv(PublicDomainEnv, "")
	t.Setenv("SUBAUD_HOME", t.TempDir())
	if err := os.MkdirAll(filepath.Dir(MachineFile()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(MachineFile(), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAToolsAddressOnYourOwnMachine(t *testing.T) {
	machineFile(t, courtMini)
	if got := PublicOrigin("diazo"); got != "https://court-mini.tail1234.ts.net:8401" {
		t.Errorf("PublicOrigin(diazo) = %q", got)
	}
	if got := PublicOrigin("muda"); got != "" {
		t.Errorf("PublicOrigin(muda) = %q, want none: it isn't listed", got)
	}
	if got := PublicDomain(); got != "" {
		t.Errorf("PublicDomain() = %q, want none: this is not billet on AWS", got)
	}
}

func TestPublicToolOnYourOwnMachine(t *testing.T) {
	machineFile(t, courtMini)
	for addr, want := range map[string]string{
		"https://court-mini.tail1234.ts.net:8401/?f=1": "diazo",
		"https://Court-Mini.tail1234.ts.net:8402":      "cast",
		"https://court-mini.tail1234.ts.net:8499/":     "",
		"http://court-mini.tail1234.ts.net:8401/":      "",
		"https://other.tail1234.ts.net:8401/":          "",
		"https://court-mini.tail1234.ts.net/":          "", // home
		"https://court-mini.tail1234.ts.net:8421/":     "", // a design
		"https://u@court-mini.tail1234.ts.net:8401/":   "",
		"http://127.0.0.1:8401/":                       "",
	} {
		if tool, ok := PublicTool(addr); tool != want || ok != (want != "") {
			t.Errorf("PublicTool(%q) = %q %v, want %q", addr, tool, ok, want)
		}
	}
}

// Port 443 is https's own, so an address with it and one with no port are the
// same, whichever of the two the file holds.
func TestPort443IsNoPort(t *testing.T) {
	for _, origin := range []string{"https://diazo.Mini.example.com", "https://diazo.mini.example.com:443"} {
		machineFile(t, `{"v":1,"name":"Mini","home":"https://mini.example.com","tools":[{"name":"diazo","origin":"`+origin+`"}]}`)
		for _, addr := range []string{"https://diazo.mini.example.com/", "https://diazo.mini.example.com:443/"} {
			if tool, ok := PublicTool(addr); !ok || tool != "diazo" {
				t.Errorf("file %q: PublicTool(%q) = %q %v, want diazo", origin, addr, tool, ok)
			}
		}
		if got := PublicOrigin("diazo"); got != "https://diazo.mini.example.com" {
			t.Errorf("file %q: PublicOrigin = %q", origin, got)
		}
	}
}

// billet on AWS wins: with PAGE_PUBLIC_DOMAIN set the file counts for nothing.
func TestBilletWinsOverTheMachineFile(t *testing.T) {
	machineFile(t, courtMini)
	t.Setenv(PublicDomainEnv, "ws.example.com")
	if m, ok := OwnMachine(); ok {
		t.Errorf("OwnMachine() = %+v on billet", m)
	}
	if got := PublicOrigin("diazo"); got != "https://diazo.ws.example.com" {
		t.Errorf("PublicOrigin(diazo) = %q", got)
	}
	if got := PublicOrigin("muda"); got != "https://muda.ws.example.com" {
		t.Errorf("PublicOrigin(muda) = %q", got)
	}
	if tool, ok := PublicTool("https://diazo.ws.example.com/"); !ok || tool != "diazo" {
		t.Errorf("PublicTool(billet's) = %q %v", tool, ok)
	}
	if tool, ok := PublicTool("https://court-mini.tail1234.ts.net:8401/"); ok {
		t.Errorf("PublicTool(the machine's) = %q on billet", tool)
	}
}

func TestABadMachineFileIsNoMachine(t *testing.T) {
	with := func(old, repl string) string { return strings.Replace(courtMini, old, repl, 1) }
	for name, body := range map[string]string{
		"broken":              courtMini[:40],
		"v 2":                 with(`"v": 1`, `"v": 2`),
		"no v":                with(`"v": 1,`, ``),
		"a tool with a path":  with(`:8401"`, `:8401/plan"`),
		"a tool with a slash": with(`:8401"`, `:8401/"`),
		"a tool on http":      with(`"https://court-mini.tail1234.ts.net:8401`, `"http://court-mini.tail1234.ts.net:8401`),
		"a bad port":          with(`:8401"`, `:84010"`),
		"an empty port":       with(`:8401"`, `:"`),
		"a query":             with(`:8401"`, `:8401?x=1"`),
		"credentials":         with(`"https://court-mini.tail1234.ts.net:8401`, `"https://u:p@court-mini.tail1234.ts.net:8401`),
		"home with a path":    with(`.ts.net",`, `.ts.net/home",`),
		"no home":             with(`"home": "https://court-mini.tail1234.ts.net",`, ``),
		"a design with path":  with(`:8421"`, `:8421/x"`),
	} {
		machineFile(t, body)
		if m, ok := OwnMachine(); ok {
			t.Errorf("%s: OwnMachine() = %+v", name, m)
		}
		if got := PublicOrigin("diazo"); got != "" {
			t.Errorf("%s: PublicOrigin(diazo) = %q", name, got)
		}
	}
}

func TestWriteMachineIsReadBackAndRemoved(t *testing.T) {
	t.Setenv(PublicDomainEnv, "")
	t.Setenv("SUBAUD_HOME", filepath.Join(t.TempDir(), "new"))
	if _, ok := OwnMachine(); ok {
		t.Fatal("a machine with no file")
	}
	if err := RemoveMachine(); err != nil {
		t.Fatalf("remove with no file: %v", err)
	}
	m := Machine{
		V: 1, Name: "Court Mini", Home: "https://court-mini.tail1234.ts.net",
		Tools:   []MachineTool{{Name: "diazo", Origin: "https://court-mini.tail1234.ts.net:8401"}},
		Designs: []string{"https://court-mini.tail1234.ts.net:8421"},
	}
	if err := WriteMachine(m); err != nil {
		t.Fatal(err)
	}
	if got, ok := OwnMachine(); !ok || !reflect.DeepEqual(got, m) {
		t.Fatalf("read back %+v %v, want %+v", got, ok, m)
	}
	st, err := os.Stat(MachineFile())
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v %v, want 0600", st.Mode(), err)
	}
	bad := m
	bad.Home += "/"
	if err := WriteMachine(bad); err == nil {
		t.Error("wrote a home with a path")
	}
	bad = m
	bad.V = 0
	if err := WriteMachine(bad); err == nil {
		t.Error("wrote a file with no v")
	}
	if got, ok := OwnMachine(); !ok || !reflect.DeepEqual(got, m) {
		t.Errorf("a refused write changed the file: %+v %v", got, ok)
	}
	if err := RemoveMachine(); err != nil {
		t.Fatal(err)
	}
	if _, ok := OwnMachine(); ok {
		t.Error("a machine after RemoveMachine")
	}
}

func TestAwayIsTheHeaderSetTo1(t *testing.T) {
	for v, want := range map[string]bool{"": false, "0": false, "true": false, "1": true} {
		r := httptest.NewRequest("GET", "/", nil)
		if v != "" {
			r.Header.Set(AwayHeader, v)
		}
		if got := Away(r); got != want {
			t.Errorf("Away with %q = %v", v, got)
		}
	}
}
