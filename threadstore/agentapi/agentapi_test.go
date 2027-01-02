package agentapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/subaud-tools/tools-common/channelmcp"
	"github.com/subaud-tools/tools-common/msgstate"
	"github.com/subaud-tools/tools-common/pageserve"
	"github.com/subaud-tools/tools-common/threadstore"
)

// call is one hook call, as the fake hooks record it.
type call struct {
	session string
	event   channelmcp.ReportEvent
	token   string
	ids     []int64
	state   msgstate.State
	text    string
}

type fx struct {
	t       *testing.T
	events  *pageserve.Events
	api     *API
	mux     *http.ServeMux
	reports []call
	replies []call
	err     error // what the hooks answer
}

func newFx(t *testing.T, root bool) *fx {
	f := &fx{t: t, events: pageserve.NewEvents()}
	dl := &pageserve.Delivery{Events: f.events}
	f.api = &API{Sessions: &Sessions{Delivery: dl}, Root: root,
		ReportTx: func(_ context.Context, session string, event channelmcp.ReportEvent, token string) error {
			f.reports = append(f.reports, call{session: session, event: event, token: token})
			return f.err
		},
		ReplyTx: func(_ context.Context, session string, ids []int64, state msgstate.State, text string) error {
			f.replies = append(f.replies, call{session: session, ids: ids, state: state, text: text})
			return f.err
		}}
	f.mux = http.NewServeMux()
	f.mux.HandleFunc("POST /api/agent/presence", f.api.Presence)
	f.mux.HandleFunc("POST /api/agent/report", f.api.Report)
	f.mux.HandleFunc("POST /api/agent/reply", f.api.Reply)
	return f
}

func (f *fx) post(path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	return w
}

func (f *fx) want(path, body string, code int) {
	f.t.Helper()
	if w := f.post(path, body); w.Code != code {
		f.t.Fatalf("%s %s: %d %s, want %d", path, body, w.Code, w.Body, code)
	}
}

// shortTTL is a presence TTL a test can wait out.
const shortTTL = 300 * time.Millisecond

func TestPresenceExpiresAfterTheTTL(t *testing.T) {
	f := newFx(t, false)
	f.api.Sessions.Delivery.TTL = shortTTL
	f.want("/api/agent/presence", `{"session":"s1","harness":"pi","label":"pi: one"}`, 204)
	if !f.api.Sessions.Present("s1") {
		t.Fatal("not present at once")
	}
	time.Sleep(shortTTL + 50*time.Millisecond)
	if f.api.Sessions.Present("s1") {
		t.Fatal("still present after the TTL")
	}
	f.want("/api/agent/presence", `{"session":"s1","harness":"pi","label":"pi: one"}`, 204)
	if !f.api.Sessions.Present("s1") {
		t.Fatal("refresh did not restore")
	}
	if f.api.Sessions.Present("") {
		t.Fatal("no session is present")
	}
}

// A session's harness and label are what its presence named; an empty one
// keeps what it named before, and a session with no label shows as its id.
func TestPresenceKeepsEachSessionsHarnessAndLabel(t *testing.T) {
	f := newFx(t, false)
	s := f.api.Sessions
	if s.Label("s1") != "s1" || s.Harness("s1") != "" {
		t.Fatalf("unknown session: %q %q", s.Label("s1"), s.Harness("s1"))
	}
	f.want("/api/agent/presence", `{"session":"s1","harness":"pi","label":"pi · x"}`, 204)
	f.want("/api/agent/presence", `{"session":"s1"}`, 204)
	if s.Label("s1") != "pi · x" || s.Harness("s1") != "pi" {
		t.Fatalf("after an empty presence: %q %q", s.Label("s1"), s.Harness("s1"))
	}
	s.Touch("s1", "claude", "")
	if s.Label("s1") != "pi · x" || s.Harness("s1") != "claude" {
		t.Fatalf("after a new harness: %q %q", s.Label("s1"), s.Harness("s1"))
	}
}

// pageserve's default presence carries where the session runs in tmux; serve
// takes it, or a channel under tmux is never present and never gets a Send.
func TestPresenceTakesTheTmuxFields(t *testing.T) {
	for _, root := range []bool{false, true} {
		f := newFx(t, root)
		body := `{"session":"s1","harness":"pi","label":"pi · x","tmux_socket":"/tmp/tmux-501/default","tmux_pane":"%1"`
		if root {
			body += `,"root":"/r"`
		}
		f.want("/api/agent/presence", body+"}", 204)
	}
}

// cull's sessions name their folder, and it must be absolute; sift's name
// none, and a body that does is refused as it was.
func TestPresenceTakesARootOnlyWhenAsked(t *testing.T) {
	f := newFx(t, true)
	for _, b := range []string{`{"session":"s1"}`, `{"session":"s1","root":"rel/dir"}`} {
		if w := f.post("/api/agent/presence", b); w.Code != 400 || !strings.Contains(w.Body.String(), "root must be an absolute path") {
			t.Fatalf("%s: %d %s", b, w.Code, w.Body)
		}
	}
	f.want("/api/agent/presence", `{"session":"s1","root":"/r"}`, 204)
	g := newFx(t, false)
	if w := g.post("/api/agent/presence", `{"session":"s1","root":"/r"}`); w.Code != 400 || !strings.Contains(w.Body.String(), `unknown field \"root\"`) {
		t.Fatalf("root without Root: %d %s", w.Code, w.Body)
	}
}

func TestPresenceNeedsASession(t *testing.T) {
	f := newFx(t, false)
	if w := f.post("/api/agent/presence", `{"label":"x"}`); w.Code != 400 || !strings.Contains(w.Body.String(), "session is required") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := f.post("/api/agent/presence", `{"session":"s1","extra":1}`); w.Code != 400 || !strings.Contains(w.Body.String(), "bad request body") {
		t.Fatalf("unknown field: %d %s", w.Code, w.Body)
	}
}

// A presence post wakes no one: a session that has just come claims on its
// own, and its presence only narrows what others may claim.
func TestPresenceEmitsNoDeliver(t *testing.T) {
	f := newFx(t, false)
	cursor := f.events.Cursor()
	f.want("/api/agent/presence", `{"session":"s1","label":"pi: one"}`, 204)
	f.want("/api/agent/presence", `{"session":"s1","label":"pi: one"}`, 204)
	f.want("/api/agent/presence", `{"session":"s2","label":"pi: two"}`, 204)
	if got := f.events.Cursor(); got != cursor {
		t.Fatalf("events after presence: cursor %s, was %s", got, cursor)
	}
}

// Held and landed name the Send's token, turn_ended none; each reaches the
// tool's ReportTx, and a reply reaches its ReplyTx, each 204. One the tool
// couldn't keep is never answered as kept: the agent would take its answer for
// given.
func TestReportsAndRepliesReachTheHooks(t *testing.T) {
	f := newFx(t, false)
	f.want("/api/agent/report", `{"session":"s1","event":"held","token":"tok"}`, 204)
	f.want("/api/agent/report", `{"session":"s1","event":"landed","token":"tok"}`, 204)
	f.want("/api/agent/report", `{"session":"s1","event":"turn_ended"}`, 204)
	want := []call{{session: "s1", event: "held", token: "tok"}, {session: "s1", event: "landed", token: "tok"}, {session: "s1", event: "turn_ended"}}
	if fmt.Sprint(f.reports) != fmt.Sprint(want) {
		t.Fatalf("reports %v, want %v", f.reports, want)
	}
	f.want("/api/agent/reply", `{"session":"s1","ids":[7,8],"state":"answered","text":"3 tests cut"}`, 204)
	if fmt.Sprint(f.replies) != fmt.Sprint([]call{{session: "s1", ids: []int64{7, 8}, state: msgstate.Answered, text: "3 tests cut"}}) {
		t.Fatalf("replies %v", f.replies)
	}
	f.err = errors.New("disk full")
	f.want("/api/agent/report", `{"session":"s1","event":"landed","token":"tok"}`, 500)
	f.want("/api/agent/reply", `{"session":"s1","ids":[7],"state":"answered","text":"x"}`, 500)
	f.err = threadstore.Refused{Reason: "send 7: not delivered to s1"}
	f.want("/api/agent/reply", `{"session":"s1","ids":[7],"state":"answered","text":"x"}`, 409)
}

func TestHeldAndLandedNeedTheSendsToken(t *testing.T) {
	f := newFx(t, false)
	for _, ev := range []string{"held", "landed"} {
		w := f.post("/api/agent/report", `{"session":"s1","event":"`+ev+`"}`)
		if w.Code != 400 || !strings.Contains(w.Body.String(), "event "+ev+" needs the send's token") {
			t.Fatalf("%s: %d %s", ev, w.Code, w.Body)
		}
	}
	if w := f.post("/api/agent/report", `{"event":"turn_ended"}`); w.Code != 400 || !strings.Contains(w.Body.String(), "session is required") {
		t.Fatalf("no session: %d %s", w.Code, w.Body)
	}
	if len(f.reports) != 0 {
		t.Fatalf("hook called: %v", f.reports)
	}
}

// A session's activity (tools-common 0.51) reaches serve too; it is taken
// and ignored rather than refused.
func TestAnActivityReportIsTakenAndIgnored(t *testing.T) {
	f := newFx(t, false)
	for _, tok := range []string{"working", "idle"} {
		f.want("/api/agent/report", `{"session":"s1","event":"activity","token":"`+tok+`"}`, 204)
	}
	if len(f.reports) != 0 {
		t.Fatalf("hook called: %v", f.reports)
	}
}

// An event a newer harness sends that the tool doesn't know yet is taken and
// ignored, not refused: a 400 would reach the harness's stderr every turn.
func TestAnUnknownReportEventIsTakenAndIgnored(t *testing.T) {
	f := newFx(t, false)
	for _, b := range []string{`{"session":"s1","event":"future_event"}`, `{"session":"s1","event":"future_event","token":"t7"}`} {
		f.want("/api/agent/report", b, 204)
	}
	if len(f.reports) != 0 {
		t.Fatalf("hook called: %v", f.reports)
	}
}

func TestAReportTheStoreFailsIs500(t *testing.T) {
	f := newFx(t, false)
	f.err = errors.New("database is locked")
	if w := f.post("/api/agent/report", `{"session":"s1","event":"turn_ended"}`); w.Code != 500 || !strings.Contains(w.Body.String(), "database is locked") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

// A move threadstore refuses, wrapped or not, is 409 with its reason; any
// other failure 500.
func TestAReplyThreadstoreRefusesIs409(t *testing.T) {
	f := newFx(t, false)
	for _, err := range []error{
		threadstore.Refused{Reason: "send 7: not delivered to s2"},
		fmt.Errorf("reply: %w", threadstore.Refused{Reason: "send 7: not delivered to s2"}),
	} {
		f.err = err
		w := f.post("/api/agent/reply", `{"session":"s2","ids":[7],"state":"answered","text":"x"}`)
		if w.Code != 409 || strings.TrimSpace(w.Body.String()) != `{"error":"send 7: not delivered to s2"}` {
			t.Fatalf("%v: %d %s", err, w.Code, w.Body)
		}
	}
	f.err = errors.New("disk full")
	if w := f.post("/api/agent/reply", `{"session":"s2","ids":[7],"state":"answered","text":"x"}`); w.Code != 500 || !strings.Contains(w.Body.String(), "disk full") {
		t.Fatalf("other: %d %s", w.Code, w.Body)
	}
	if w := f.post("/api/agent/reply", `{"ids":[7],"state":"answered","text":"x"}`); w.Code != 400 || !strings.Contains(w.Body.String(), "session is required") {
		t.Fatalf("no session: %d %s", w.Code, w.Body)
	}
}

// A body over BodyLimit is refused, not read whole (cull's 1 MB by default;
// sift sets 4 MB).
func TestABodyOverTheLimitIsRefused(t *testing.T) {
	f := newFx(t, false)
	big := `{"session":"s1","label":"` + strings.Repeat("x", 1<<20) + `"}`
	if w := f.post("/api/agent/presence", big); w.Code != 400 {
		t.Fatalf("over 1 MB: %d", w.Code)
	}
	f.api.BodyLimit = 4 << 20
	f.want("/api/agent/presence", big, 204)
}
