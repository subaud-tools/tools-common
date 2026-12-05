package splitpage

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func serveTabs(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(NewTabs().Handler())
	t.Cleanup(srv.Close)
	return srv
}

// post sends body to /api/split/<call> and returns the status and the list
// the server answered with (zero when it refused).
func post(t *testing.T, srv *httptest.Server, call string, body any) (int, TabList) {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.Post(srv.URL+"/api/split/"+call, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var list TabList
	if res.StatusCode == http.StatusOK {
		if err := json.NewDecoder(res.Body).Decode(&list); err != nil {
			t.Fatal(err)
		}
	}
	return res.StatusCode, list
}

func list(t *testing.T, srv *httptest.Server, session string) TabList {
	t.Helper()
	res, err := http.Get(srv.URL + "/api/split/tabs?session=" + url.QueryEscape(session))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET tabs: %d", res.StatusCode)
	}
	var l TabList
	if err := json.NewDecoder(res.Body).Decode(&l); err != nil {
		t.Fatal(err)
	}
	return l
}

func open(t *testing.T, srv *httptest.Server, session, address string, pinned bool) TabList {
	t.Helper()
	code, l := post(t, srv, "open", OpenRequest{Session: session, Address: address, Title: address, Pinned: pinned})
	if code != http.StatusOK {
		t.Fatalf("open %s: %d", address, code)
	}
	return l
}

func addresses(l TabList) []string {
	var out []string
	for _, tb := range l.Tabs {
		out = append(out, tb.Address)
	}
	return out
}

const (
	pageA = "http://127.0.0.1:4001/"
	pageB = "http://127.0.0.1:4002/review"
)

func TestOpenAddsATabAndShowsIt(t *testing.T) {
	srv := serveTabs(t)
	open(t, srv, "s1", pageA, false)
	l := open(t, srv, "s1", pageB, false)
	if got := addresses(l); len(got) != 2 || got[0] != pageA || got[1] != pageB {
		t.Fatalf("tabs = %v", got)
	}
	if l.Selected != l.Tabs[1].ID {
		t.Fatalf("selected %q, want the new tab %q", l.Selected, l.Tabs[1].ID)
	}
	if got := list(t, srv, "s1"); got.Selected != l.Selected || len(got.Tabs) != 2 {
		t.Fatalf("GET tabs = %+v", got)
	}
}

func TestOpenAnOpenAddressSelectsIt(t *testing.T) {
	srv := serveTabs(t)
	first := open(t, srv, "s1", pageA, false)
	open(t, srv, "s1", pageB, false)
	l := open(t, srv, "s1", pageA, false)
	if len(l.Tabs) != 2 {
		t.Fatalf("opened twice: %v", addresses(l))
	}
	if l.Selected != first.Tabs[0].ID {
		t.Fatalf("selected %q, want the open tab %q", l.Selected, first.Tabs[0].ID)
	}
}

// A tab opened behind joins the bar without changing which tab shows, marked
// new until it is first shown; an address already open stays as it was.
func TestOpenBehindKeepsTheShownTab(t *testing.T) {
	srv := serveTabs(t)
	lesson := open(t, srv, "s1", pageA, true)
	code, l := post(t, srv, "open", OpenRequest{Session: "s1", Address: pageB, Title: "File", Behind: true})
	if code != http.StatusOK {
		t.Fatalf("open behind: %d", code)
	}
	if got := addresses(l); len(got) != 2 || got[1] != pageB {
		t.Fatalf("tabs = %v", got)
	}
	if l.Selected != lesson.Selected {
		t.Fatalf("selected %q, want the shown tab %q", l.Selected, lesson.Selected)
	}
	if l.Tabs[0].New || !l.Tabs[1].New {
		t.Fatalf("new = %v, %v; want false, true", l.Tabs[0].New, l.Tabs[1].New)
	}
	// Opened behind again, after the user moved to it and back: still not shown.
	post(t, srv, "select", SelectRequest{Session: "s1", ID: l.Tabs[1].ID})
	post(t, srv, "select", SelectRequest{Session: "s1", ID: lesson.Selected})
	code, l = post(t, srv, "open", OpenRequest{Session: "s1", Address: pageB, Title: "File", Behind: true})
	if code != http.StatusOK || len(l.Tabs) != 2 || l.Selected != lesson.Selected {
		t.Fatalf("open an open address behind: %d %+v", code, l)
	}
	if l.Tabs[1].New {
		t.Fatalf("a tab already seen is marked new again: %+v", l.Tabs[1])
	}
}

// Showing a tab clears its new mark: Select, or Close showing it as a neighbour.
func TestShowingATabClearsNew(t *testing.T) {
	tabs := NewTabs()
	lesson, _ := tabs.Open(OpenRequest{Session: "s", Address: pageA, Title: "Lesson", Pinned: true})
	l, _ := tabs.Open(OpenRequest{Session: "s", Address: pageB, Title: "File", Behind: true})
	file := l.Tabs[1].ID
	l, err := tabs.Select("s", file)
	if err != nil {
		t.Fatal(err)
	}
	if l.Tabs[1].New {
		t.Fatal("select left the tab marked new")
	}
	_, _ = tabs.Select("s", lesson.Selected)
	l, _ = tabs.Open(OpenRequest{Session: "s", Address: "http://127.0.0.1:4003/", Title: "Three", Behind: true})
	third := l.Tabs[2].ID
	_, _ = tabs.Select("s", file)
	l, err = tabs.Close("s", file)
	if err != nil {
		t.Fatal(err)
	}
	if l.Selected != third || l.Tabs[1].New {
		t.Fatalf("after closing the shown tab: selected %q, tabs %+v", l.Selected, l.Tabs)
	}
}

// With nothing showing, a tab opened behind shows: an empty bar has no tab to
// keep showing.
func TestOpenBehindIntoAnEmptyBarShowsIt(t *testing.T) {
	l, err := NewTabs().Open(OpenRequest{Session: "s", Address: pageA, Title: "A", Behind: true})
	if err != nil {
		t.Fatal(err)
	}
	if l.Selected != l.Tabs[0].ID || l.Tabs[0].New {
		t.Fatalf("open behind into an empty bar: %+v", l)
	}
}

// Opening behind is one change, so the page draws once and never shows the
// new tab.
func TestStreamSendsOneListForAnOpenBehind(t *testing.T) {
	srv := serveTabs(t)
	lesson := open(t, srv, "s1", pageA, true)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/split/stream?session=s1", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	events := make(chan TabList, 8)
	go func() {
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				var l TabList
				if json.Unmarshal([]byte(data), &l) == nil {
					events <- l
				}
			}
		}
		close(events)
	}()
	<-events // the list now
	post(t, srv, "open", OpenRequest{Session: "s1", Address: pageB, Title: "File", Behind: true})
	got := <-events
	if len(got.Tabs) != 2 || got.Selected != lesson.Selected {
		t.Fatalf("after open behind: %+v", got)
	}
	select {
	case more := <-events:
		t.Fatalf("a second event after one open behind: %+v", more)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestOpenKeepsTypes(t *testing.T) {
	srv := serveTabs(t)
	code, l := post(t, srv, "open", OpenRequest{Session: "s1", Address: pageA, Title: "Lesson", Pinned: true, Types: true})
	if code != http.StatusOK {
		t.Fatalf("open: %d", code)
	}
	open(t, srv, "s1", pageB, false)
	got := list(t, srv, "s1")
	if !got.Tabs[0].Types || got.Tabs[1].Types {
		t.Fatalf("types = %v, %v; want true, false", got.Tabs[0].Types, got.Tabs[1].Types)
	}
	if !l.Tabs[0].Types {
		t.Fatalf("open's answer lost types: %+v", l.Tabs[0])
	}
}

func TestOpenRefusesANonLocalAddress(t *testing.T) {
	srv := serveTabs(t)
	for _, addr := range []string{
		"https://github.com/",
		"http://example.com:4001/",
		"https://127.0.0.1:4001/",
		"http://localhost:4001/",
		"http://127.0.0.1/",
		"javascript:alert(1)",
	} {
		if code, _ := post(t, srv, "open", OpenRequest{Session: "s1", Address: addr}); code != http.StatusBadRequest {
			t.Errorf("open %q: %d, want 400", addr, code)
		}
	}
	if l := list(t, srv, "s1"); len(l.Tabs) != 0 {
		t.Fatalf("refused addresses were opened: %v", addresses(l))
	}
}

func TestSelect(t *testing.T) {
	srv := serveTabs(t)
	l := open(t, srv, "s1", pageA, false)
	open(t, srv, "s1", pageB, false)
	code, got := post(t, srv, "select", SelectRequest{Session: "s1", ID: l.Tabs[0].ID})
	if code != http.StatusOK || got.Selected != l.Tabs[0].ID {
		t.Fatalf("select: %d %+v", code, got)
	}
	if code, _ := post(t, srv, "select", SelectRequest{Session: "s1", ID: "nope"}); code != http.StatusNotFound {
		t.Fatalf("select an unknown tab: %d, want 404", code)
	}
}

func TestCloseShowsANeighbour(t *testing.T) {
	srv := serveTabs(t)
	open(t, srv, "s1", pageA, false)
	l := open(t, srv, "s1", pageB, false)
	code, got := post(t, srv, "close", CloseRequest{Session: "s1", ID: l.Tabs[1].ID})
	if code != http.StatusOK {
		t.Fatalf("close: %d", code)
	}
	if a := addresses(got); len(a) != 1 || a[0] != pageA {
		t.Fatalf("tabs after close = %v", a)
	}
	if got.Selected != got.Tabs[0].ID {
		t.Fatalf("selected %q after closing the shown tab, want %q", got.Selected, got.Tabs[0].ID)
	}
}

func TestCloseRefusesAPinnedTab(t *testing.T) {
	srv := serveTabs(t)
	l := open(t, srv, "s1", pageA, true)
	if !l.Tabs[0].Pinned {
		t.Fatal("tab not pinned")
	}
	if code, _ := post(t, srv, "close", CloseRequest{Session: "s1", ID: l.Tabs[0].ID}); code != http.StatusConflict {
		t.Fatalf("close a pinned tab: %d, want 409", code)
	}
	if got := list(t, srv, "s1"); len(got.Tabs) != 1 {
		t.Fatal("the pinned tab was closed")
	}
}

func TestSessionsAreKeptApart(t *testing.T) {
	srv := serveTabs(t)
	open(t, srv, "s1", pageA, false)
	l2 := open(t, srv, "s2", pageB, false)
	if a := addresses(list(t, srv, "s1")); len(a) != 1 || a[0] != pageA {
		t.Fatalf("s1 = %v", a)
	}
	if a := addresses(l2); len(a) != 1 || a[0] != pageB {
		t.Fatalf("s2 = %v", a)
	}
	// A tab of one session can't be closed through another.
	if code, _ := post(t, srv, "close", CloseRequest{Session: "s1", ID: l2.Tabs[0].ID}); code != http.StatusNotFound {
		t.Fatalf("close s2's tab as s1: %d, want 404", code)
	}
}

func TestStreamSendsTheListAfterEachChange(t *testing.T) {
	srv := serveTabs(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/split/stream?session=s1", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type %q", ct)
	}
	events := bufio.NewReader(res.Body)
	next := func() TabList {
		t.Helper()
		for {
			line, err := events.ReadString('\n')
			if err != nil {
				t.Fatal(err)
			}
			if data, ok := strings.CutPrefix(line, "data: "); ok {
				var l TabList
				if err := json.Unmarshal([]byte(data), &l); err != nil {
					t.Fatal(err)
				}
				return l
			}
		}
	}
	if l := next(); len(l.Tabs) != 0 {
		t.Fatalf("first event %+v, want the empty list", l)
	}
	l := open(t, srv, "s1", pageA, false)
	if got := next(); len(got.Tabs) != 1 || got.Selected != l.Selected {
		t.Fatalf("after open: %+v", got)
	}
	open(t, srv, "s2", pageB, false) // another session's change is not sent here
	post(t, srv, "close", CloseRequest{Session: "s1", ID: l.Tabs[0].ID})
	if got := next(); len(got.Tabs) != 0 {
		t.Fatalf("after close: %+v", got)
	}
}

// A tab opened with no title takes the title of its server's front page, read
// without the address's query, so a tool's ?t= token never reaches the label.
func TestOpenWithNoTitleTakesThePagesTitle(t *testing.T) {
	var asked string
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.RequestURI()
		_, _ = w.Write([]byte("<!doctype html><html><head><title> diazo </title></head></html>"))
	}))
	defer page.Close()
	tabs := NewTabs()
	list, err := tabs.Open(OpenRequest{Session: "s", Address: page.URL + "/?t=secret&f=1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := list.Tabs[0].Title; got != "diazo" {
		t.Errorf("title = %q, want diazo", got)
	}
	if asked != "/" {
		t.Errorf("asked the page for %q, want /", asked)
	}
}

// A page that gives no title is labelled by its host and port, never its query.
func TestOpenWithNoTitleFallsBackToTheHost(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer page.Close()
	list, err := NewTabs().Open(OpenRequest{Session: "s", Address: page.URL + "/?t=secret"})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := list.Tabs[0].Title, strings.TrimPrefix(page.URL, "http://"); got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
}

// A tool moves a tab it keeps, pinned or not, to a new address in place: the
// lesson page comes back on a new port after a restart, and stays one tab.
func TestReplaceMovesATabInPlace(t *testing.T) {
	tabs := NewTabs()
	if _, err := tabs.Open(OpenRequest{Session: "s", Address: "http://127.0.0.1:1/a", Title: "One"}); err != nil {
		t.Fatal(err)
	}
	list, _ := tabs.Open(OpenRequest{Session: "s", Address: "http://127.0.0.1:2/lesson", Title: "Lesson", Pinned: true, Types: true})
	id := list.Selected
	list, err := tabs.Replace("s", id, "http://127.0.0.1:3/lesson")
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tabs) != 2 {
		t.Fatalf("tabs %+v, want two", list.Tabs)
	}
	got := list.Tabs[1]
	if got.ID != id || got.Address != "http://127.0.0.1:3/lesson" || got.Title != "Lesson" || !got.Pinned || !got.Types {
		t.Fatalf("replaced tab %+v", got)
	}
	if list.Selected != id {
		t.Errorf("selected %q, want %q as before", list.Selected, id)
	}
	if _, err := tabs.Replace("s", id, "https://github.com/"); !errors.Is(err, ErrNotLocal) {
		t.Errorf("a non-local address: %v", err)
	}
	if _, err := tabs.Replace("s", "tab-99", "http://127.0.0.1:4/x"); !errors.Is(err, ErrNoTab) {
		t.Errorf("an unknown tab: %v", err)
	}
}

// A tool's page opened while a tab shows that tool's front page moves that tab
// to it, in place, as a tool's front-page browser tab is moved to the page:
// the walk opens galley's front page as a tab, then galley_open opens the
// document, and the learner should see one galley tab, which a reload of the
// split page brings back on the document.
func TestOpenMovesTheToolsFrontPageTabToThePage(t *testing.T) {
	tabs := NewTabs()
	front, _ := tabs.Open(OpenRequest{Session: "s", Address: "http://127.0.0.1:4005/?t=abc", Title: "galley"})
	frontID := front.Selected
	other, _ := tabs.Open(OpenRequest{Session: "s", Address: "http://127.0.0.1:4006/", Title: "diazo"})
	l, err := tabs.Open(OpenRequest{Session: "s", Address: "http://127.0.0.1:4005/d/readme", Title: "README.md"})
	if err != nil {
		t.Fatal(err)
	}
	if got := addresses(l); len(got) != 2 || got[0] != "http://127.0.0.1:4005/d/readme" || got[1] != "http://127.0.0.1:4006/" {
		t.Fatalf("tabs = %v, want the front page moved in place", got)
	}
	if l.Tabs[0].ID != frontID || l.Tabs[0].Title != "README.md" || l.Selected != frontID {
		t.Fatalf("moved tab %+v, selected %q; want id %q, the page's title, shown", l.Tabs[0], l.Selected, frontID)
	}
	// A tab already on one of the tool's pages is not a front page: another
	// page of the tool opens beside it.
	l, _ = tabs.Open(OpenRequest{Session: "s", Address: "http://127.0.0.1:4005/d/other"})
	if len(l.Tabs) != 3 {
		t.Fatalf("tabs = %v, want a third", addresses(l))
	}
	// diazo's plan is its front page's path with the plan in the query: the
	// front page (only the token in its query) moves to it.
	_, _ = tabs.Open(OpenRequest{Session: "d", Address: "http://127.0.0.1:4008/?t=abc", Title: "diazo"})
	l, _ = tabs.Open(OpenRequest{Session: "d", Address: "http://127.0.0.1:4008/?t=abc&f=plan1"})
	if got := addresses(l); len(got) != 1 || got[0] != "http://127.0.0.1:4008/?t=abc&f=plan1" {
		t.Fatalf("diazo: tabs = %v, want the front page moved to the plan", got)
	}
	// Behind, the front page still moves, and what shows stays.
	_, _ = tabs.Open(OpenRequest{Session: "s", Address: "http://127.0.0.1:4007/", Title: "cast"})
	_, _ = tabs.Select("s", other.Selected)
	l, _ = tabs.Open(OpenRequest{Session: "s", Address: "http://127.0.0.1:4007/guide", Behind: true})
	if got := addresses(l); len(got) != 4 || got[3] != "http://127.0.0.1:4007/guide" || l.Selected != other.Selected {
		t.Fatalf("behind: tabs = %v selected %q", got, l.Selected)
	}
}

// The place a host gives: the workspace, and the switch's tools, diazo on
// pageA's server (up) and galley on another (down).
const (
	diazoHref  = "http://127.0.0.1:4001/"
	galleyHref = "http://127.0.0.1:4003/"
)

func testPlace(string) (Place, bool) {
	return Place{Workspace: "tools-workspace", Home: "http://127.0.0.1:4000/", Tools: []PlaceTool{
		{Name: "diazo", Href: diazoHref, Up: true},
		{Name: "galley", Href: galleyHref, Up: false},
	}}, true
}

// serveTabsWith serves tabs whose host gives testPlace and start (nil: no Start).
func serveTabsWith(t *testing.T, start func(ctx context.Context, name string) (string, error)) (*Tabs, *httptest.Server) {
	t.Helper()
	tabs := NewTabs()
	tabs.Place(testPlace)
	if start != nil {
		tabs.Start(start)
	}
	srv := httptest.NewServer(tabs.Handler())
	t.Cleanup(srv.Close)
	return tabs, srv
}

// postTool presses a tool: the status, the list, and the body's text.
func postTool(t *testing.T, srv *httptest.Server, name string) (int, TabList, string) {
	t.Helper()
	b, _ := json.Marshal(ToolRequest{Session: "s1", Name: name})
	res, err := http.Post(srv.URL+"/api/split/tool", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, _ := io.ReadAll(res.Body)
	var l TabList
	if res.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, &l); err != nil {
			t.Fatal(err)
		}
	}
	return res.StatusCode, l, string(body)
}

func TestPlaceIsWhatTheHostGives(t *testing.T) {
	get := func(srv *httptest.Server) (int, Place) {
		res, err := http.Get(srv.URL + "/api/split/place?session=s1")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		var p Place
		if res.StatusCode == http.StatusOK {
			if err := json.NewDecoder(res.Body).Decode(&p); err != nil {
				t.Fatal(err)
			}
		}
		return res.StatusCode, p
	}
	if code, _ := get(serveTabs(t)); code != http.StatusNotFound {
		t.Fatalf("no Place hook: %d, want 404", code)
	}
	none := NewTabs()
	none.Place(func(string) (Place, bool) { return Place{}, false })
	srv := httptest.NewServer(none.Handler())
	t.Cleanup(srv.Close)
	if code, _ := get(srv); code != http.StatusNotFound {
		t.Fatalf("a host with no place: %d, want 404", code)
	}
	_, srv = serveTabsWith(t, nil)
	code, p := get(srv)
	if code != http.StatusOK || p.Workspace != "tools-workspace" || len(p.Tools) != 2 || p.Tools[0].Name != "diazo" || !p.Tools[0].Up {
		t.Fatalf("place: %d %+v", code, p)
	}
}

func TestToolMovesItsTabToTheFrontPage(t *testing.T) {
	_, srv := serveTabsWith(t, func(context.Context, string) (string, error) {
		t.Error("Start called for a tool that is up")
		return "", nil
	})
	plan := open(t, srv, "s1", diazoHref+"?plan=p1", false).Selected
	open(t, srv, "s1", pageB, false)
	code, l, body := postTool(t, srv, "diazo")
	if code != http.StatusOK {
		t.Fatalf("tool diazo: %d %s", code, body)
	}
	if len(l.Tabs) != 2 || l.Selected != plan || l.Tabs[0].ID != plan || l.Tabs[0].Address != diazoHref {
		t.Fatalf("tool diazo: selected %q of %v, want the plan's tab %q moved to %s", l.Selected, addresses(l), plan, diazoHref)
	}
	// With the front page showing, a second press changes nothing.
	code, again, body := postTool(t, srv, "diazo")
	if code != http.StatusOK {
		t.Fatalf("tool diazo again: %d %s", code, body)
	}
	if !reflect.DeepEqual(again, l) {
		t.Fatalf("a second press changed the list:\n%+v\nwas\n%+v", again, l)
	}
}

func TestToolOpensItsFrontPage(t *testing.T) {
	_, srv := serveTabsWith(t, func(context.Context, string) (string, error) {
		t.Error("Start called for a tool that is up")
		return "", nil
	})
	open(t, srv, "s1", pageB, false)
	code, l, body := postTool(t, srv, "diazo")
	if code != http.StatusOK {
		t.Fatalf("tool diazo: %d %s", code, body)
	}
	if len(l.Tabs) != 2 || l.Tabs[1].Address != diazoHref || l.Tabs[1].Title != "diazo" || l.Selected != l.Tabs[1].ID {
		t.Fatalf("tool diazo: %+v", l)
	}
}

func TestToolStartsAToolThatIsDown(t *testing.T) {
	started := []string{}
	_, srv := serveTabsWith(t, func(_ context.Context, name string) (string, error) {
		started = append(started, name)
		return galleyHref + "?t=tok", nil
	})
	code, l, body := postTool(t, srv, "galley")
	if code != http.StatusOK {
		t.Fatalf("tool galley: %d %s", code, body)
	}
	if len(started) != 1 || started[0] != "galley" {
		t.Fatalf("started %v, want [galley]", started)
	}
	if len(l.Tabs) != 1 || l.Tabs[0].Address != galleyHref+"?t=tok" || l.Selected != l.Tabs[0].ID {
		t.Fatalf("tool galley: %+v", l)
	}
}

// A tool that went down while its tab stayed open is started before its tab
// is moved to its front page.
func TestToolStartsAToolThatIsDownThoughItHasATab(t *testing.T) {
	started := []string{}
	_, srv := serveTabsWith(t, func(_ context.Context, name string) (string, error) {
		started = append(started, name)
		return galleyHref + "?t=tok", nil
	})
	tab := open(t, srv, "s1", galleyHref+"?doc=d1", false).Selected
	code, l, body := postTool(t, srv, "galley")
	if code != http.StatusOK {
		t.Fatalf("tool galley: %d %s", code, body)
	}
	if len(started) != 1 || started[0] != "galley" {
		t.Fatalf("started %v, want [galley]", started)
	}
	if len(l.Tabs) != 1 || l.Selected != tab || l.Tabs[0].ID != tab || l.Tabs[0].Address != galleyHref+"?t=tok" {
		t.Fatalf("tool galley: selected %q of %v, want its tab %q moved to the started page", l.Selected, addresses(l), tab)
	}
	_, srv = serveTabsWith(t, func(context.Context, string) (string, error) {
		return "", errors.New("galley: address already in use")
	})
	open(t, srv, "s1", galleyHref+"?doc=d1", false)
	if code, _, body := postTool(t, srv, "galley"); code != http.StatusInternalServerError || !strings.Contains(body, "address already in use") {
		t.Fatalf("a failed start with a tab: %d %q", code, body)
	}
}

func TestToolSaysWhyItCouldNotStart(t *testing.T) {
	_, srv := serveTabsWith(t, func(context.Context, string) (string, error) {
		return "", errors.New("galley: address already in use")
	})
	if code, _, body := postTool(t, srv, "galley"); code != http.StatusInternalServerError || !strings.Contains(body, "galley: address already in use") {
		t.Fatalf("a failed start: %d %q", code, body)
	}
	_, srv = serveTabsWith(t, nil)
	if code, _, _ := postTool(t, srv, "galley"); code != http.StatusConflict {
		t.Fatalf("a tool down with no Start: %d, want 409", code)
	}
	if code, _, _ := postTool(t, srv, "cull"); code != http.StatusNotFound {
		t.Fatalf("a tool not in the place: %d, want 404", code)
	}
	if code, _, _ := postTool(t, serveTabs(t), "diazo"); code != http.StatusNotFound {
		t.Fatalf("no place: %d, want 404", code)
	}
}

func TestATabOnAToolsHostSaysItsTool(t *testing.T) {
	_, srv := serveTabsWith(t, nil)
	open(t, srv, "s1", diazoHref+"?plan=p1", false)
	open(t, srv, "s1", pageB, false)
	l := list(t, srv, "s1")
	if len(l.Tabs) != 2 || l.Tabs[0].Tool != "diazo" || l.Tabs[1].Tool != "" {
		t.Fatalf("tools: %+v", l.Tabs)
	}
}

// Only the first tab on a tool's host is the tool's: a later page on that
// host (diazo opened at a second plan) is an other page, in the slim row, so
// it can be reached; pressing the tool shows the first.
func TestOnlyTheFirstTabOnAToolsHostIsTheTools(t *testing.T) {
	_, srv := serveTabsWith(t, nil)
	first := open(t, srv, "s1", diazoHref+"?plan=p1", false).Selected
	second := open(t, srv, "s1", diazoHref+"?plan=p2", false).Selected
	l := list(t, srv, "s1")
	if len(l.Tabs) != 2 || l.Tabs[0].Tool != "diazo" || l.Tabs[1].Tool != "" {
		t.Fatalf("tools: %+v", l.Tabs)
	}
	code, l, body := postTool(t, srv, "diazo")
	if code != http.StatusOK || l.Selected != first {
		t.Fatalf("tool diazo: %d %s, selected %q, want the first tab %q (not %q)", code, body, l.Selected, first, second)
	}
}

// Two presses of a tool that is down while it starts start it once, and both
// show its one tab.
func TestToolStartsOnceForPressesWhileItStarts(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	release := make(chan struct{})
	_, srv := serveTabsWith(t, func(context.Context, string) (string, error) {
		mu.Lock()
		calls++
		mu.Unlock()
		<-release
		return galleyHref, nil
	})
	type answer struct {
		code int
		l    TabList
	}
	answers := make(chan answer, 2)
	for range 2 {
		go func() {
			b, _ := json.Marshal(ToolRequest{Session: "s1", Name: "galley"})
			res, err := http.Post(srv.URL+"/api/split/tool", "application/json", bytes.NewReader(b))
			if err != nil {
				answers <- answer{}
				return
			}
			defer func() { _ = res.Body.Close() }()
			var l TabList
			_ = json.NewDecoder(res.Body).Decode(&l)
			answers <- answer{res.StatusCode, l}
		}()
	}
	time.Sleep(200 * time.Millisecond) // both calls are in
	close(release)
	for range 2 {
		a := <-answers
		if a.code != http.StatusOK || len(a.l.Tabs) != 1 || a.l.Tabs[0].Address != galleyHref {
			t.Fatalf("a press: %d %+v", a.code, a.l)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if calls != 1 {
		t.Fatalf("Start called %d times, want 1", calls)
	}
}

// pasteImage posts body as contentType to /api/split/paste and returns the
// status and the path the server answered (empty when it refused).
func pasteImage(t *testing.T, srv *httptest.Server, contentType string, body []byte) (int, string) {
	t.Helper()
	res, err := http.Post(srv.URL+"/api/split/paste", contentType, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var got PasteResponse
	if res.StatusCode == http.StatusOK {
		if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
	}
	return res.StatusCode, got.Path
}

// onePixelPNG is a whole 1x1 PNG.
var onePixelPNG = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\x0f\x00\x00\x01\x01\x00\x05\x18\xd8N\x00\x00\x00\x00IEND\xaeB`\x82")

func TestPasteSavesAnImage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	srv := serveTabs(t)
	code, path := pasteImage(t, srv, "image/png", onePixelPNG)
	if code != http.StatusOK {
		t.Fatalf("paste a PNG: %d", code)
	}
	if filepath.Dir(path) != os.TempDir() || !strings.HasPrefix(filepath.Base(path), "paste-") || filepath.Ext(path) != ".png" {
		t.Fatalf("path %q, want paste-*.png in %s", path, os.TempDir())
	}
	b, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(b, onePixelPNG) {
		t.Fatalf("saved %d bytes (%v), want the pasted %d", len(b), err, len(onePixelPNG))
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v (%v), want 0600", fi.Mode().Perm(), err)
	}
}

func TestPasteRefusesWhatIsNotAnImage(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	srv := serveTabs(t)
	if code, _ := pasteImage(t, srv, "text/plain", []byte("hello")); code != http.StatusUnsupportedMediaType {
		t.Fatalf("text body: %d, want 415", code)
	}
	// Called a PNG, but its bytes say text.
	if code, _ := pasteImage(t, srv, "image/png", []byte("hello")); code != http.StatusUnsupportedMediaType {
		t.Fatalf("text called a PNG: %d, want 415", code)
	}
}

func TestPasteRefusesAnImageOverTheCap(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	srv := serveTabs(t)
	big := append(append([]byte{}, onePixelPNG...), make([]byte, maxPaste)...)
	if code, _ := pasteImage(t, srv, "image/png", big); code != http.StatusRequestEntityTooLarge {
		t.Fatalf("over the cap: %d, want 413", code)
	}
}
