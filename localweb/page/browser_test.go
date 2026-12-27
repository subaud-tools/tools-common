package page

import (
	"context"
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The kit's JS is tested in headless Chrome: each testdata/<name>.test.js
// suite runs under testdata/run.html, served with the kit at /_kit/ exactly as
// a tool's page is. They run only when KIT_BROWSER is set (just verify-slow,
// and CI's browser job, set KIT_BROWSER=required, where a missing browser is a
// failure); the gate's go test leaves it unset, so they skip there and a slow
// or racing browser never fails the gate.

func chromePath() string {
	if p := os.Getenv("KIT_CHROME"); p != "" {
		return p
	}
	for _, name := range []string{"chrome-headless-shell", "google-chrome", "google-chrome-stable", "chromium", "chromium-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	mac := "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
	if _, err := os.Stat(mac); err == nil {
		return mac
	}
	return ""
}

func needChrome(t *testing.T) string {
	t.Helper()
	if os.Getenv("KIT_BROWSER") == "" {
		t.Skip("KIT_BROWSER unset; just verify-slow runs the kit's JS tests")
	}
	p := chromePath()
	if p == "" {
		if os.Getenv("KIT_BROWSER") == "required" {
			t.Fatal("KIT_BROWSER=required but no Chrome found (set KIT_CHROME)")
		}
		t.Skip("no Chrome; set KIT_CHROME to run the kit's JS tests")
	}
	return p
}

// dumpDOM loads url in headless Chrome and returns the DOM after scripts ran.
// It stops reading at </html> and kills the browser: full Chrome on macOS
// leaves an updater child holding stdout open long after the dump.
func dumpDOM(t *testing.T, url string, extra ...string) (string, error) {
	t.Helper()
	chrome := needChrome(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	// --use-mock-keychain and --password-store=basic: Chrome with a fresh
	// profile asks the macOS keychain for its "Chrome Safe Storage" key at
	// start, and on a developer's Mac each launch raised a "Keychain Not
	// Found" dialog on their screen (13 at once, 11 December 2026).
	args := []string{"--disable-gpu", "--no-first-run", "--no-default-browser-check", "--use-mock-keychain", "--password-store=basic",
		"--user-data-dir=" + profileDir(t), "--virtual-time-budget=15000"}
	args = append(append(args, extra...), "--dump-dom", url)
	if !strings.Contains(filepath.Base(chrome), "headless-shell") {
		args = append([]string{"--headless=new"}, args...)
	}
	cmd := exec.CommandContext(ctx, chrome, args...)
	cmd.WaitDelay = time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", err
	}
	var buf strings.Builder
	chunk := make([]byte, 32<<10)
	for !strings.Contains(buf.String(), "</html>") {
		n, err := stdout.Read(chunk)
		buf.Write(chunk[:n])
		if err != nil {
			break
		}
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if ctx.Err() != nil {
		return buf.String(), ctx.Err()
	}
	return buf.String(), nil
}

// profileDir is Chrome's throwaway profile. Not t.TempDir: on Linux, Chrome's
// child processes outlive the killed browser for a moment and keep writing
// here, which fails t.TempDir's strict cleanup. Removal is retried, best-effort.
func profileDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "kit-chrome-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for i := 0; i < 20; i++ {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
	return dir
}

var resultRE = regexp.MustCompile(`(?s)<pre id="result">(.*?)</pre>`)

func serveTestdata(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.FileServerFS(With(os.DirFS("testdata"))))
	t.Cleanup(srv.Close)
	return srv
}

// browserResult runs one suite and returns its result text.
func browserResult(t *testing.T, name string, extra ...string) (string, error) {
	t.Helper()
	srv := serveTestdata(t)
	dom, err := dumpDOM(t, srv.URL+"/run.html?t="+name, extra...)
	if err != nil {
		return "", err
	}
	m := resultRE.FindStringSubmatch(dom)
	if m == nil {
		return "", &noResult{dom}
	}
	return html.UnescapeString(m[1]), nil
}

type noResult struct{ dom string }

func (e *noResult) Error() string { return "no result in page:\n" + e.dom }

func runBrowser(t *testing.T, name string, extra ...string) {
	t.Helper()
	res, err := browserResult(t, name, extra...)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(res, "PASS ") {
		t.Fatalf("%s:\n%s", name, res)
	}
	t.Log(strings.SplitN(res, "\n", 2)[0])
}

func TestJSSmoke(t *testing.T) { runBrowser(t, "smoke") }

func TestHarnessReportsFailure(t *testing.T) {
	res, err := browserResult(t, "fail")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(res, "FAIL 1") || !strings.Contains(res, "deliberate") {
		t.Fatalf("want a reported failure, got %q", res)
	}
}
func TestJSTheme(t *testing.T)      { runBrowser(t, "theme") }
func TestJSKeys(t *testing.T)       { runBrowser(t, "keys") }
func TestJSApi(t *testing.T)        { runBrowser(t, "api") }
func TestJSLive(t *testing.T)       { runBrowser(t, "live") }
func TestJSSignin(t *testing.T)     { runBrowser(t, "signin") }
func TestJSDom(t *testing.T)        { runBrowser(t, "dom") }
func TestJSKit(t *testing.T)        { runBrowser(t, "kit") }
func TestJSSelection(t *testing.T)  { runBrowser(t, "selection") }
func TestJSSheet(t *testing.T)      { runBrowser(t, "sheet", "--window-size=1280,900") }
func TestJSSearch(t *testing.T)     { runBrowser(t, "search") }
func TestJSShare(t *testing.T)      { runBrowser(t, "share") }
func TestJSEnter(t *testing.T)      { runBrowser(t, "enter") }
func TestJSFrame(t *testing.T)      { runBrowser(t, "frame") }
func TestJSIndex(t *testing.T)      { runBrowser(t, "index") }
func TestJSThread(t *testing.T)     { runBrowser(t, "thread") }
func TestJSTrack(t *testing.T)      { runBrowser(t, "track") }
func TestJSDrafts(t *testing.T)     { runBrowser(t, "drafts") }
func TestJSAttach(t *testing.T)     { runBrowser(t, "attach") }
func TestJSElsewhere(t *testing.T)  { runBrowser(t, "elsewhere") }
func TestJSFrontpage(t *testing.T)  { runBrowser(t, "frontpage") }
func TestJSTabs(t *testing.T)       { runBrowser(t, "tabs") }
func TestJSDraftlist(t *testing.T)  { runBrowser(t, "draftlist") }
func TestJSNeeds(t *testing.T)      { runBrowser(t, "needs") }
func TestJSApprove(t *testing.T)    { runBrowser(t, "approve") }
func TestJSAnswers(t *testing.T)    { runBrowser(t, "answers") }
func TestJSProse(t *testing.T)      { runBrowser(t, "prose") }
func TestJSDecision(t *testing.T)   { runBrowser(t, "decision") }
func TestJSRecord(t *testing.T)     { runBrowser(t, "record") }
func TestJSTour(t *testing.T)       { runBrowser(t, "tour") }
func TestJSGuide(t *testing.T)      { runBrowser(t, "guide") }
func TestJSSpotlight(t *testing.T)  { runBrowser(t, "spotlight") }
func TestJSViewer(t *testing.T)     { runBrowser(t, "viewer") }
func TestJSDiff(t *testing.T)       { runBrowser(t, "diff") }
func TestJSRepopick(t *testing.T)   { runBrowser(t, "repopick") }
func TestJSTags(t *testing.T)       { runBrowser(t, "tags") }
func TestJSBoxes(t *testing.T)      { runBrowser(t, "boxes") }
func TestJSMockup(t *testing.T)     { runBrowser(t, "mockup") }
func TestJSCopybox(t *testing.T)    { runBrowser(t, "copybox") }
func TestJSCopybutton(t *testing.T) { runBrowser(t, "copybutton") }
func TestJSFileEditor(t *testing.T) { runBrowser(t, "fileeditor") }
func TestJSTiles(t *testing.T)      { runBrowser(t, "tiles") }
func TestJSWizard(t *testing.T)     { runBrowser(t, "wizard") }
func TestJSTree(t *testing.T)       { runBrowser(t, "tree") }
func TestJSVersion(t *testing.T)    { runBrowser(t, "version") }
func TestJSSwitch(t *testing.T)     { runBrowser(t, "switch") }
func TestJSScreens(t *testing.T)    { runBrowser(t, "screens") }
func TestJSLiveCard(t *testing.T)   { runBrowser(t, "livecard", "--window-size=1400,1000") }
func TestJSPins(t *testing.T)       { runBrowser(t, "pins") }
func TestJSNoteAt(t *testing.T)     { runBrowser(t, "noteat", "--window-size=1400,900") }
func TestJSBarFold(t *testing.T)    { runBrowser(t, "barfold", "--window-size=1700,1000") }
func TestJSAsks(t *testing.T)       { runBrowser(t, "asks") }
func TestJSMarks(t *testing.T)      { runBrowser(t, "marks") }
func TestJSFields(t *testing.T)     { runBrowser(t, "fields", "--window-size=1200,900") }
func TestJSVault(t *testing.T)      { runBrowser(t, "vault") }

// TestBootLookBeforeModules: a page served with the look dark in pages.json
// has data-theme="dark" before any module runs (no flash), and pressing the
// Light / dark control opens the settings at Pages and stores nothing.
func TestBootLookBeforeModules(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("SUBAUD_HOME", "")
	if err := os.MkdirAll(filepath.Dir(LookPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(LookPath(), []byte(`{"look":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := serveTestdata(t)
	dom, err := dumpDOM(t, srv.URL+"/look.html")
	if err != nil {
		t.Fatal(err)
	}
	m := resultRE.FindStringSubmatch(dom)
	if m == nil {
		t.Fatalf("no result in page:\n%s", dom)
	}
	var got struct {
		Before, Mode string
		Went, Stored []string
	}
	if err := json.Unmarshal([]byte(html.UnescapeString(m[1])), &got); err != nil {
		t.Fatal(err)
	}
	if got.Before != "dark" || got.Mode != "dark" {
		t.Errorf("look before modules %q, initTheme %q; want dark and dark", got.Before, got.Mode)
	}
	if len(got.Went) != 1 || got.Went[0] != "/api/kit/settings?of=pages" {
		t.Errorf("the control went to %v, want /api/kit/settings?of=pages", got.Went)
	}
	if len(got.Stored) != 0 {
		t.Errorf("localStorage holds %v after the control was pressed; want nothing", got.Stored)
	}
}
