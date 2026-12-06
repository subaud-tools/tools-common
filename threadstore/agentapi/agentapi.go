// Package agentapi is the agent side of a page's serve whose Sends are
// threadstore's: which sessions are connected, with each one's harness and
// label (Sessions, over pageserve.Delivery's presence), and the presence,
// report and reply routes (API). The tool keeps its own threadstore work in
// one transaction behind API's hooks, ReportTx and ReplyTx, with what it
// does alongside (cull's per-project event, sift's revision bump), and its
// own claim, review and status routes.
//
// It imports only what tools-common v0.171.0 already has, so the threadstore
// module's requirement on the root module can stay there.
package agentapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sync"

	"github.com/subaud-tools/tools-common/channelmcp"
	"github.com/subaud-tools/tools-common/msgstate"
	"github.com/subaud-tools/tools-common/pageserve"
	"github.com/subaud-tools/tools-common/threadstore"
)

// Sessions is each session's harness and label, as its presence names them;
// whether it is present is Delivery's. Set Delivery; the rest is ready to
// use.
type Sessions struct {
	Delivery *pageserve.Delivery

	mu sync.Mutex
	m  map[string]*session
}

type session struct {
	harness, label string
}

// Touch registers or refreshes session id's presence. An empty harness or
// label keeps the one registered before.
func (s *Sessions) Touch(id, harness, label string) {
	s.Delivery.Touch(id)
	if harness == "" && label == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]*session{}
	}
	cur := s.m[id]
	if cur == nil {
		cur = &session{}
		s.m[id] = cur
	}
	if harness != "" {
		cur.harness = harness
	}
	if label != "" {
		cur.label = label
	}
}

// Present reports whether session id checked in within the Delivery's TTL.
func (s *Sessions) Present(id string) bool {
	return id != "" && s.Delivery.Present(id)
}

// Label is how session id is shown: its label, or id with none.
func (s *Sessions) Label(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur := s.m[id]; cur != nil && cur.label != "" {
		return cur.label
	}
	return id
}

// Harness is the harness session id named, "" with none.
func (s *Sessions) Harness(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur := s.m[id]; cur != nil {
		return cur.harness
	}
	return ""
}

// API is the presence, report and reply routes over Sessions and the tool's
// hooks.
type API struct {
	Sessions *Sessions
	// Root makes presence take the session's folder, "root", and refuse one
	// that isn't absolute (cull, whose sessions cover the projects in their
	// folder). Without it a body naming root is refused as an unknown field.
	Root bool
	// BodyLimit is the most of a request body read (0: 1 MB).
	BodyLimit int64
	// ReportTx applies a harness's held, landed or turn_ended report for
	// session (held and landed name the Send's token; turn_ended none), in
	// one transaction with whatever the tool does alongside.
	ReportTx func(ctx context.Context, session string, event channelmcp.ReportEvent, token string) error
	// ReplyTx settles Sends ids for session, all or nothing, in one
	// transaction with whatever the tool does alongside. A threadstore.Refused
	// (wrapped or not) is answered 409 with its reason.
	ReplyTx func(ctx context.Context, session string, ids []int64, state msgstate.State, text string) error
}

// presence is a presence post's body; presenceRoot is it with the root.
type presence struct {
	Session         string `json:"session"`
	Harness         string `json:"harness"`
	Label           string `json:"label"`
	pageserve.Where        // where it runs in tmux: pageserve sends it, serve has no use for it yet
}

type presenceRoot struct {
	presence
	Root string `json:"root"`
}

// Presence is POST /api/agent/presence: a session checks in, naming its
// harness and label. It is 204, and wakes no one: a session that has just
// come claims on its own, and its presence only narrows what others may
// claim.
func (a *API) Presence(w http.ResponseWriter, r *http.Request) {
	var b presenceRoot
	var into any = &b.presence
	if a.Root {
		into = &b
	}
	if err := a.decode(r, into); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if b.Session == "" {
		writeErr(w, http.StatusBadRequest, "session is required")
		return
	}
	if a.Root && !filepath.IsAbs(b.Root) {
		writeErr(w, http.StatusBadRequest, "root must be an absolute path")
		return
	}
	a.Sessions.Touch(b.Session, b.Harness, b.Label)
	w.WriteHeader(http.StatusNoContent)
}

// Report is POST /api/agent/report: the harness says a Send it was handed
// (named by its claim's report token) is held while the agent is mid-turn,
// or landed in the agent's session, or that the session's turn ended.
// Held and landed need the token. Activity, or an event a newer harness
// added, is taken and ignored, not refused: a 400 would reach the harness's
// stderr every turn.
func (a *API) Report(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Session string                 `json:"session"`
		Event   channelmcp.ReportEvent `json:"event"`
		Token   string                 `json:"token"`
	}
	if err := a.decode(r, &b); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	switch {
	case b.Session == "":
		writeErr(w, http.StatusBadRequest, "session is required")
		return
	case b.Event == channelmcp.ReportTurnEnded:
	case b.Event != channelmcp.ReportHeld && b.Event != channelmcp.ReportLanded:
		w.WriteHeader(http.StatusNoContent)
		return
	case b.Token == "":
		writeErr(w, http.StatusBadRequest, "event "+string(b.Event)+" needs the send's token")
		return
	}
	if err := a.ReportTx(r.Context(), b.Session, b.Event, b.Token); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Reply is POST /api/agent/reply: the agent marks Sends delivered to it
// working (with its line), answered, declined or failed (with its reply),
// all or nothing. It is 204; a move threadstore refuses is 409 with the
// reason.
func (a *API) Reply(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Session string         `json:"session"`
		IDs     []int64        `json:"ids"`
		State   msgstate.State `json:"state"`
		Text    string         `json:"text"`
	}
	if err := a.decode(r, &b); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if b.Session == "" {
		writeErr(w, http.StatusBadRequest, "session is required")
		return
	}
	err := a.ReplyTx(r.Context(), b.Session, b.IDs, b.State, b.Text)
	var no threadstore.Refused
	switch {
	case errors.As(err, &no):
		writeErr(w, http.StatusConflict, no.Reason)
	case err != nil:
		writeErr(w, http.StatusInternalServerError, err.Error())
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// decode reads r's JSON body into v, refusing a field v doesn't have.
func (a *API) decode(r *http.Request, v any) error {
	limit := a.BodyLimit
	if limit <= 0 {
		limit = 1 << 20
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, limit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("bad request body: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
