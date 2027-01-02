package conformance

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/localweb"
	"github.com/subaud-tools/tools-common/pageserve"
)

func scratchServer(t *testing.T) Server {
	t.Helper()
	return Server{Tool: "scratch", Binary: Build(t, "./testdata/scratch"), Args: []string{"serve"}, Channel: true, Quiet: time.Second,
		Send: scratchSend, PresenceTTL: scratchTTL}
}

// scratchTTL is scratch's presence TTL (its own short test clock).
const scratchTTL = 2 * time.Second

// scratchSend records a Send for folder the way scratch's page would.
func scratchSend(e pageserve.Entry, folder string) error {
	req, err := http.NewRequest(http.MethodPost, e.Loopback()+"/api/conformance-send?folder="+url.QueryEscape(folder), nil)
	if err != nil {
		return err
	}
	req.Header.Set(localweb.TokenHeader, e.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 300 {
		return &pageserve.StatusError{Tool: "scratch", Code: resp.StatusCode}
	}
	return nil
}

// A server built only from pageserve passes, with no code of its own for the
// rules.
func TestAServerBuiltOnlyFromPageservePasses(t *testing.T) {
	Check(t, scratchServer(t))
}

// With PAGE_PUBLIC_DOMAIN set the entry advertises a public address no test
// can reach, and every rule still reaches the server on its loopback address.
// The serve gets no PAGE_PUBLIC_DOMAIN from the test's environment, so the
// domain goes in through Server.Env.
func TestAServerOnAPublicDomainPasses(t *testing.T) {
	t.Setenv(localweb.PublicDomainEnv, "ws.example.com")
	s := scratchServer(t)
	s.Env = append(s.Env, localweb.PublicDomainEnv+"=ws.example.com")
	Check(t, s)
}

// On a person's own machine (machine.json) the entry advertises the address the
// file gives, with no token in the link, and every rule still passes on the
// server's loopback address.
func TestAServerOnYourOwnMachinePasses(t *testing.T) {
	t.Setenv(localweb.PublicDomainEnv, "")
	s := scratchServer(t)
	s.Machine = &localweb.Machine{V: 1, Name: "Mini", Home: "https://mini.example.ts.net",
		Tools: []localweb.MachineTool{{Name: "scratch", Origin: "https://mini.example.ts.net:8401"}}}
	Check(t, s)

	c := newScratch(t, s)
	e, err := c.start()
	if err != nil {
		t.Fatal(err)
	}
	if e.Base != "https://mini.example.ts.net:8401" || e.URL != e.Base+"/" {
		t.Errorf("base %q, url %q: the serve didn't read the machine file", e.Base, e.URL)
	}
	if err := c.stop(); err != nil {
		t.Error(err)
	}
}

// A server that doesn't read the machine file fails: here it looks in another
// config folder, and advertises its loopback address. So does one that hands
// out a link with the token in it there.
func TestAServerThatIgnoresTheMachineFileFails(t *testing.T) {
	t.Setenv(localweb.PublicDomainEnv, "")
	s := scratchServer(t)
	s.Machine = &localweb.Machine{V: 1, Name: "Mini", Home: "https://mini.example.ts.net",
		Tools: []localweb.MachineTool{{Name: "scratch", Origin: "https://mini.example.ts.net:8401"}}}
	s.Env = []string{"SCRATCH_BREAK=link"}
	if err := runRule(t, s, "build"); err == nil || !strings.Contains(err.Error(), "link has its token") {
		t.Fatalf("a link with the token: %v", err)
	}
	s.Env = []string{"SUBAUD_HOME=" + t.TempDir()}
	err := runRule(t, s, "build")
	if err == nil || !strings.Contains(err.Error(), "want https://mini.example.ts.net:8401") {
		t.Fatalf("%v", err)
	}
}

// Each rule fails on a server that breaks it, which proves the check can fail:
// delivering has a server for each way a message goes wrong.
func TestEachRuleFailsOnAServerThatBreaksIt(t *testing.T) {
	stale, arrive := staleWait, arriveWait
	staleWait, arriveWait = 2*time.Second, 2*time.Second
	t.Cleanup(func() { staleWait, arriveWait = stale, arrive })
	s := scratchServer(t)
	for _, tc := range []struct {
		rule  string
		want  string // in the failure
		broke string // what the server breaks; "": the rule's own name
	}{
		{rule: "token", want: "changed across a restart"},
		{rule: "idle", want: "exited"},
		{rule: "stale", want: "never marked stale"},
		{rule: "tabs", want: "tabs.json"},
		{rule: "build", want: "X-Tool-Build"},
		{rule: "skills", want: "skills install"},
		{rule: "stop", want: "cookie alone"},
		{rule: "delivers", want: "more than one session", broke: "twice"},
		{rule: "delivers", want: "queued before the sessions connected: 2 of 3 Sends never arrived", broke: "lost"},
		{rule: "delivers", want: "was killed: 1 of . Sends never arrived", broke: "gone"},
		{rule: "delivers", want: "as serve restarted: 1 of . Sends never arrived", broke: "restart"},
	} {
		if tc.broke == "" {
			tc.broke = tc.rule
		}
		t.Run(tc.rule+" "+tc.broke, func(t *testing.T) {
			broken := s
			broken.Env = []string{"SCRATCH_BREAK=" + tc.broke}
			err := runRule(t, broken, tc.rule)
			if err == nil {
				t.Fatal("the rule passed on a server that breaks it")
			}
			if !regexp.MustCompile(tc.want).MatchString(err.Error()) {
				t.Fatalf("failed for another reason: %v", err)
			}
		})
	}
}

// A tool with no channel has no skill to ship.
func TestAToolWithNoChannelNeedsNoSkillsCommand(t *testing.T) {
	s := scratchServer(t)
	s.Channel = false
	s.Env = []string{"SCRATCH_BREAK=skills"}
	if err := runRule(t, s, "skills"); err != nil {
		t.Fatal(err)
	}
}

// A skill named apart from its tool is found under its own name, and only there.
func TestASkillNamedApartIsCheckedUnderItsName(t *testing.T) {
	s := scratchServer(t)
	s.Env = []string{"SCRATCH_SKILL=reviewing-a-document"}
	s.SkillName = "reviewing-a-document"
	if err := runRule(t, s, "skills"); err != nil {
		t.Fatal(err)
	}
	s.SkillName = ""
	err := runRule(t, s, "skills")
	if err == nil || !regexp.MustCompile("no scratch/SKILL.md").MatchString(err.Error()) {
		t.Fatalf("%v", err)
	}
}

// A tool with no channel has no delivers rule to pass.
func TestAToolWithNoChannelIsNotCheckedForDelivery(t *testing.T) {
	s := scratchServer(t)
	s.Channel = false
	s.Env = []string{"SCRATCH_BREAK=twice"}
	if err := runRule(t, s, "delivers"); err != nil {
		t.Fatal(err)
	}
}

// A tool with a channel and no Send hook fails delivers, saying what is missing.
func TestAChannelWithoutSendFailsDelivers(t *testing.T) {
	s := scratchServer(t)
	s.Send = nil
	err := runRule(t, s, "delivers")
	if err == nil || !regexp.MustCompile("Server.Send").MatchString(err.Error()) {
		t.Fatalf("%v", err)
	}
}

// The serve's environment comes from testenv.Env: nothing that names the
// machine's live setup passes through from the test's, HOME is the scratch
// home, and the tool's own home and Server.Env still apply on top.
func TestTheServeGetsNoneOfTheLiveSetup(t *testing.T) {
	live := map[string]string{
		"XDG_CONFIG_HOME":    "/real/config",
		"BILLET_HOME":        "/real/billet",
		"SUBAUD_TOKEN":       "secret-token",
		"SUBAUD_HOME":        "/real/subaud",
		"PAGE_PUBLIC_DOMAIN": "real.example.com",
	}
	for k, v := range live {
		t.Setenv(k, v)
	}
	bin := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := newScratch(t, Server{Tool: "env-check", Binary: bin, Env: []string{"ENV_CHECK_CLOCK=1s"}})
	env := c.env()
	value := func(k string) (string, bool) {
		v, ok := "", false
		for _, kv := range env {
			if key, val, found := strings.Cut(kv, "="); found && key == k {
				v, ok = val, true // the last one wins, as exec takes it
			}
		}
		return v, ok
	}
	for k, real := range live {
		if v, _ := value(k); v == real {
			t.Errorf("the serve gets the test's %s", k)
		}
	}
	if v, _ := value("XDG_CONFIG_HOME"); !strings.HasPrefix(v, c.home+string(filepath.Separator)) {
		t.Error("XDG_CONFIG_HOME is not in the scratch home")
	}
	if v, _ := value("HOME"); v != c.home {
		t.Error("HOME is not the scratch home")
	}
	if v, _ := value("ENV_CHECK_HOME"); v == "" || v != os.Getenv("ENV_CHECK_HOME") {
		t.Error("ENV_CHECK_HOME is not the scratch tool home")
	}
	if v, _ := value("ENV_CHECK_CLOCK"); v != "1s" {
		t.Error("ENV_CHECK_CLOCK is not Server.Env's")
	}
}
