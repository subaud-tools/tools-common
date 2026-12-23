package pageserve

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/subaud-tools/tools-common/localweb"
)

var loopback = regexp.MustCompile(`^http://127\.0\.0\.1:[0-9]+$`)

// With the setting unset the entry is as before, and local names the same
// loopback server as base.
func TestTheEntryKeepsALoopbackAddress(t *testing.T) {
	t.Setenv(localweb.PublicDomainEnv, "")
	startRun(t, Options{})
	e, err := LiveFor("cull").Running()
	if err != nil {
		t.Fatal(err)
	}
	if !loopback.MatchString(e.Local) || e.Base != e.Local {
		t.Fatalf("local %q, base %q: want one loopback address", e.Local, e.Base)
	}
	if !strings.HasPrefix(e.URL, e.Base+"/?t=") {
		t.Fatalf("url %q is not on base %q", e.URL, e.Base)
	}
}

// With PAGE_PUBLIC_DOMAIN set the entry advertises the tool's public page,
// token and all, and keeps its loopback server in local.
func TestTheEntryIsPublicWithTheSetting(t *testing.T) {
	t.Setenv(localweb.PublicDomainEnv, "ws.example.com")
	startRun(t, Options{})
	e, err := LiveFor("cull").Running()
	if err != nil {
		t.Fatal(err)
	}
	if e.Base != "https://cull.ws.example.com" {
		t.Fatalf("base %q, want https://cull.ws.example.com", e.Base)
	}
	if e.URL != "https://cull.ws.example.com/?t="+e.Token {
		t.Fatalf("url %q, want the public page with the token", e.URL)
	}
	if !loopback.MatchString(e.Local) {
		t.Fatalf("local %q, want the loopback server", e.Local)
	}
}

// Every caller on the machine reaches the server through local, never the
// public base: a client call and Stop both work with the setting set.
func TestCallersReachThePublicServerOnLoopback(t *testing.T) {
	t.Setenv(localweb.PublicDomainEnv, "ws.example.com")
	r := startRun(t, Options{})
	live := LiveFor("cull")
	cl := NewClient(live, nil)
	if code, err := cl.Do(context.Background(), http.MethodGet, "/api/ping", nil, nil); err != nil || code != http.StatusOK {
		t.Fatalf("client call: %d %v", code, err)
	}
	if err := Stop(context.Background(), live); err != nil {
		t.Fatalf("stop: %v", err)
	}
	wait(t, r)
}

// The tool PAGE_PUBLIC_HOME names advertises the bare domain.
func TestTheHomeToolsEntryIsTheBareDomain(t *testing.T) {
	t.Setenv(localweb.PublicDomainEnv, "ws.example.com")
	t.Setenv(localweb.PublicHomeEnv, "cull")
	startRun(t, Options{})
	e, err := LiveFor("cull").Running()
	if err != nil {
		t.Fatal(err)
	}
	if e.Base != "https://ws.example.com" || e.URL != "https://ws.example.com/?t="+e.Token {
		t.Fatalf("base %q, url %q: want the bare domain", e.Base, e.URL)
	}
}

// PageURL is the address a tool hands out for a page OnStart was given: the
// tool's public origin with the setting, path and token kept; unchanged without.
func TestPageURLIsThePublicPageWithTheSetting(t *testing.T) {
	const local = "http://127.0.0.1:38971/api/docs/abc/?t=tok"
	t.Setenv(localweb.PublicDomainEnv, "")
	if got := PageURL("galley", local); got != local {
		t.Fatalf("unset: %q, want %q", got, local)
	}
	t.Setenv(localweb.PublicDomainEnv, "scratch.diazo.subaud.io")
	if got, want := PageURL("galley", local), "https://galley.scratch.diazo.subaud.io/api/docs/abc/?t=tok"; got != want {
		t.Fatalf("set: %q, want %q", got, want)
	}
	if got := PageURL("galley", "not a url"); got != "not a url" {
		t.Fatalf("not a url: %q", got)
	}
}

// Another name the workspace's proxy sends here reaches Options.OtherHosts,
// and none of the server's own routes: not /api/stop with the token.
func TestAnotherHostReachesOtherHostsAlone(t *testing.T) {
	startRun(t, Options{OtherHosts: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(localweb.TokenHeader) != "" {
			t.Error("the token reached OtherHosts")
		}
		w.WriteHeader(http.StatusTeapot)
	})})
	e, err := LiveFor("cull").Running()
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, e.Local+"/api/stop", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "design-0123456789abcdef.ws.example.com"
	req.Header.Set(localweb.TokenHeader, e.Token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusTeapot || res.Header.Get(BuildHeader) != "" {
		t.Fatalf("status %d build %q, want OtherHosts' own answer", res.StatusCode, res.Header.Get(BuildHeader))
	}
}
