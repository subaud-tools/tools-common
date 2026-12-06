package channelmcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// Schema is s, a tool's JSON input schema, as Tool.InputSchema takes it.
func Schema(s string) json.RawMessage { return json.RawMessage(s) }

// Pretty is v as indented JSON, a tool's answer.
func Pretty(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

// OneLine makes an error message one line: each newline becomes "; " and
// runs of white space one space.
func OneLine(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", "; ")), " ")
}

// ReplyDescription is a Send tool's <tool>_reply description (cull's and
// sift's).
const ReplyDescription = "Settle the user's Sends by id (each event's send_id), all or nothing: working with one line on what you are doing, then answered with a short report, or declined or failed with why. The page shows each Send's state with your line. Only the session a Send was delivered to may answer it."

// ReplySchema is <tool>_reply's input schema: the Send ids, the state and
// the text, all required.
const ReplySchema = `{"type":"object","properties":{` +
	`"ids":{"type":"array","items":{"type":"integer"},"description":"the sends this is for: each event's send_id"},` +
	`"state":{"type":"string","enum":["working","answered","declined","failed"]},` +
	`"text":{"type":"string","description":"working: one line on what you are doing; answered: a short report; declined or failed: why"}},` +
	`"required":["ids","state","text"]}`

// ReplyTool is tool's reply tool, <tool>_reply ("cull_reply"); Reply is its
// handler.
func ReplyTool(tool string) Tool {
	return Tool{Name: tool + "_reply", Description: ReplyDescription, InputSchema: Schema(ReplySchema)}
}

// Do is one call to the tool's serve: method, path, a JSON body and where
// to decode the answer (nil to ignore), returning the status code.
// pageserve.Client.Do is one.
type Do func(ctx context.Context, method, path string, body, out any) (int, error)

// Reply is <tool>_reply's handler: it posts {session, ids, state, text} to
// serve's POST /api/agent/reply through do and answers the ids and the
// state. A session with no id has no Sends to answer. A refusal (409) is
// its reason alone, read from an error with a Status() (code, msg) method,
// as pageserve.StatusError has; any other error comes back as it is.
func Reply(ctx context.Context, tool string, do Do, session string, ids []int64, state, text string) (string, error) {
	if session == "" {
		return "", errors.New("this " + tool + " channel has no session id (not running under Claude Code or pi), so it has no sends to answer")
	}
	if _, err := do(ctx, http.MethodPost, "/api/agent/reply", map[string]any{
		"session": session, "ids": ids, "state": state, "text": text}, nil); err != nil {
		var se interface{ Status() (int, string) }
		if errors.As(err, &se) {
			if code, msg := se.Status(); code == http.StatusConflict {
				return "", errors.New(msg)
			}
		}
		return "", err
	}
	return Pretty(map[string]any{"ids": ids, "state": state}), nil
}
