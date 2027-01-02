package pageserve

import (
	"context"

	"net/http/httptest"

	"strings"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/localweb"
)

var inTmux = Where{Socket: "/tmp/tmux-501/default", Pane: "%3"}

// fakeProj replaces cast for the test: answer gives each call's output and
// exit code by its subcommand, and every call is recorded.
func fakeProj(t *testing.T, answer func(sub string) ([]byte, int, error)) *[][]string {
	t.Helper()
	calls := &[][]string{}
	was := Proj
	Proj = func(_ context.Context, args ...string) ([]byte, int, error) {
		*calls = append(*calls, args)
		return answer(args[0])
	}
	t.Cleanup(func() { Proj = was })
	return calls
}

// withTerminal says the session's terminal state as terminal, and window succeeds.
func withTerminal(t *testing.T, terminal string) *[][]string {
	t.Helper()
	return fakeProj(t, func(sub string) ([]byte, int, error) {
		if sub == "terminal" {
			return []byte(terminal), 0, nil
		}
		return []byte("{}"), 0, nil
	})
}

func eventsWithTabs() *Events {
	ev := NewEvents()
	ev.Tabs = localweb.NewTabs(nil)
	return ev
}

// A session with a Chrome window gets the page there, beside its terminal and
// keeping the terminal's view, and no tab is touched.
func TestShowInTheSessionsWindow(t *testing.T) {
	calls := withTerminal(t, `{"state":"attached","window":true}`)
	ev := eventsWithTabs()
	ev.Tabs.Seen("front", "")
	env := map[string]string{"TMUX": "/tmp/tmux-501/default,123,0", "TMUX_PANE": "%3"}
	if got := Show(WhereFrom(func(k string) string { return env[k] }), "http://x/p", ev, "p"); got != ShowWindow {
		t.Fatalf("the session has a window, and the page went to %q", got)
	}
	last := strings.Join((*calls)[len(*calls)-1], " ")
	if last != "window --socket /tmp/tmux-501/default --pane %3 --right http://x/p --keep-view --json" {
		t.Fatalf("opened beside the session with %q", last)
	}
	if c := ev.Tabs.Pick("p"); c.Kind != localweb.TabMove {
		t.Fatalf("a tab was moved: %+v", c)
	}
}

// With no window, an open tab takes the page: a front-page tab is asked to move
// to it, and counts as there from now. A tab on another page is left alone, and
// a closed one counts no more.
func TestShowMovesAFrontPageTab(t *testing.T) {
	withTerminal(t, `{"state":"detached"}`)
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	ev := NewEvents()
	ev.Tabs = localweb.NewTabs(func() time.Time { return now })
	checksIn := func(tab, page string) {
		ev.Poll(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/poll?tab="+tab+"&page="+page, nil))
	}
	if got := Show(inTmux, "u", ev, "p"); got != ShowOpened {
		t.Fatalf("no tab is open, and the answer is %q", got)
	}
	checksIn("busy", "other")
	if got := Show(inTmux, "u", ev, "p"); got != ShowReused {
		t.Fatalf("a tab on another page lists it, and the answer is %q", got)
	}
	if evs, _, _ := ev.after(0); len(evs) != 0 {
		t.Fatalf("a tab on another page was moved: %+v", evs)
	}
	checksIn("front", "")
	if got := Show(inTmux, "u", ev, "p"); got != ShowReused {
		t.Fatalf("a front-page tab is open, and the answer is %q", got)
	}
	evs, _, _ := ev.after(0)
	if len(evs) != 1 || evs[0].Type != "show" || string(evs[0].Data) != `{"page":"p","tab":"front"}` {
		t.Fatalf("events %+v", evs)
	}
	checksIn("idle", "")
	if got := Show(inTmux, "u", ev, "p"); got != ShowReused {
		t.Fatalf("a tab shows the page, and the answer is %q", got)
	}
	if evs, _, _ := ev.after(0); len(evs) != 1 {
		t.Fatalf("a tab shows the page, and another was moved: %+v", evs)
	}
	now = now.Add(localweb.TabSilence + time.Second)
	if got := Show(inTmux, "u", ev, "p"); got != ShowOpened {
		t.Fatalf("every tab is closed, and the answer is %q", got)
	}
}
