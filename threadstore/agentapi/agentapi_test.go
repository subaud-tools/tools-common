package agentapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
