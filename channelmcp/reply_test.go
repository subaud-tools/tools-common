package channelmcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/subaud-tools/tools-common/channelmcp"
	"github.com/subaud-tools/tools-common/pageserve"
)

// The reply tool's schema is the contract with every agent: pin it (cull's
// and sift's, byte for byte).
const wantReply = `{"type":"object","properties":{` +
	`"ids":{"type":"array","items":{"type":"integer"},"description":"the sends this is for: each event's send_id"},` +
	`"state":{"type":"string","enum":["working","answered","declined","failed"]},` +
	`"text":{"type":"string","description":"working: one line on what you are doing; answered: a short report; declined or failed: why"}},` +
	`"required":["ids","state","text"]}`

func TestTheReplyToolIsPinned(t *testing.T) {
	tl := channelmcp.ReplyTool("cull")
	if tl.Name != "cull_reply" {
		t.Errorf("name %q", tl.Name)
	}
	if string(tl.InputSchema) != wantReply || !json.Valid(tl.InputSchema) {
		t.Errorf("schema %s", tl.InputSchema)
	}
	if !strings.HasPrefix(tl.Description, "Settle the user's Sends by id (each event's send_id), all or nothing") ||
		!strings.HasSuffix(tl.Description, "Only the session a Send was delivered to may answer it.") {
		t.Errorf("description %q", tl.Description)
	}
}

// fakeDo records the call and answers err.
type fakeDo struct {
	method, path string
	body         any
	err          error
}

func (f *fakeDo) do(_ context.Context, method, path string, body, _ any) (int, error) {
	f.method, f.path, f.body = method, path, body
	if f.err != nil {
		return 0, f.err
	}
	return http.StatusNoContent, nil
}

func TestReplyPostsTheSendsAndAnswersThem(t *testing.T) {
	f := &fakeDo{}
	got, err := channelmcp.Reply(context.Background(), "sift", f.do, "s1", []int64{3, 4}, "answered", "applied: one PR")
	if err != nil {
		t.Fatal(err)
	}
	if f.method != http.MethodPost || f.path != "/api/agent/reply" {
		t.Errorf("called %s %s", f.method, f.path)
	}
	b, _ := json.Marshal(f.body)
	if string(b) != `{"ids":[3,4],"session":"s1","state":"answered","text":"applied: one PR"}` {
		t.Errorf("body %s", b)
	}
	if got != "{\n  \"ids\": [\n    3,\n    4\n  ],\n  \"state\": \"answered\"\n}" {
		t.Errorf("answer %q", got)
	}
}

// A move the lifecycle refuses (409) reaches the agent as serve's reason
// alone; any other failure as it is.
func TestAReplyServeRefusesIsItsReasonAlone(t *testing.T) {
	f := &fakeDo{err: &pageserve.StatusError{Tool: "cull", Code: http.StatusConflict, Msg: "send 7: not delivered to s2"}}
	if _, err := channelmcp.Reply(context.Background(), "cull", f.do, "s2", []int64{7}, "answered", "x"); err == nil || err.Error() != "send 7: not delivered to s2" {
		t.Fatalf("409: %v", err)
	}
	other := &pageserve.StatusError{Tool: "cull", Code: http.StatusBadRequest, Msg: "session is required"}
	f.err = other
	if _, err := channelmcp.Reply(context.Background(), "cull", f.do, "s2", []int64{7}, "answered", "x"); !errors.Is(err, other) {
		t.Fatalf("400: %v", err)
	}
	down := pageserve.ErrNoServe
	f.err = down
	if _, err := channelmcp.Reply(context.Background(), "cull", f.do, "s2", []int64{7}, "answered", "x"); !errors.Is(err, down) {
		t.Fatalf("no serve: %v", err)
	}
}

func TestAChannelWithNoSessionHasNoSendsToAnswer(t *testing.T) {
	f := &fakeDo{}
	_, err := channelmcp.Reply(context.Background(), "cull", f.do, "", []int64{1}, "answered", "x")
	if err == nil || err.Error() != "this cull channel has no session id (not running under Claude Code or pi), so it has no sends to answer" {
		t.Fatalf("err %v", err)
	}
	if f.path != "" {
		t.Errorf("called serve: %s", f.path)
	}
}

func TestOneLine(t *testing.T) {
	if got := channelmcp.OneLine("git failed\n  exit 1\n\tfatal:  no"); got != "git failed; exit 1; fatal: no" {
		t.Errorf("OneLine = %q", got)
	}
}

func TestPrettyAndSchema(t *testing.T) {
	if got := channelmcp.Pretty(map[string]int{"a": 1}); got != "{\n  \"a\": 1\n}" {
		t.Errorf("Pretty = %q", got)
	}
	if got := channelmcp.Schema(`{"type":"object"}`); string(got) != `{"type":"object"}` {
		t.Errorf("Schema = %s", got)
	}
}
