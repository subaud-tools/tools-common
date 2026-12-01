package wire

import (
	"net/http"
	"net/url"
)

// StateOp is one of the state API's calls: the last part of its path.
//
// The state API, the one source billet's state service and the store's
// billet backend both follow:
//   - Every op is a POST to StatePath(workspace, tool, op) with the op's
//     request type as its JSON body, answered with its response type:
//     get (GetRequest, GetResponse), query (QueryRequest, QueryResponse),
//     write (WriteRequest, WriteResponse), changes (ChangesRequest,
//     ChangesResponse), files/put (FilePutRequest, FilePutResponse),
//     files/get (FileGetRequest, FileGetResponse) and ticket (TicketRequest,
//     TicketResponse).
//   - Every call carries the header X-Billet: 1.
//   - A refusal is an Error body with the status StatusOf its code: 400 bad
//     request (and too large, and the reload answer), 403 a machine of another
//     workspace or no X-Billet header, 404 no grant (the same as an unknown
//     workspace or tool), 409 a failed condition, 503 busy (the write lost the
//     race for the scope's counter five times; nothing was written).
//   - The websocket opens at the TicketResponse's URL with the ticket as the
//     query parameter TicketParam. The server sends Push frames; a client
//     sends PingFrame inside the idle limit and the server answers with a Push
//     of type PushPong.
type StateOp string

// The state API's ops.
const (
	OpGet     StateOp = "get"
	OpQuery   StateOp = "query"
	OpWrite   StateOp = "write"
	OpChanges StateOp = "changes"
	OpFilePut StateOp = "files/put"
	OpFileGet StateOp = "files/get"
	OpTicket  StateOp = "ticket"
)

// Values lists the ops.
func (StateOp) Values() []string {
	return []string{string(OpGet), string(OpQuery), string(OpWrite), string(OpChanges),
		string(OpFilePut), string(OpFileGet), string(OpTicket)}
}

// StatePrefix is the start of every state API path.
const StatePrefix = "/api/state/"

// StatePath is op's path for the tool's store in workspace:
// /api/state/{workspace}/{tool}/{op}, the workspace path-escaped.
func StatePath(workspace string, tool Tool, op StateOp) string {
	return StatePrefix + url.PathEscape(workspace) + "/" + url.PathEscape(string(tool)) + "/" + string(op)
}

// TicketParam is the websocket address's query parameter that carries the
// ticket.
const TicketParam = "ticket"

// PingFrame is the text frame a client sends to keep its websocket inside the
// idle limit; the server answers with a Push of type PushPong.
const PingFrame = `{"type":"ping"}`

// StatusOf is the HTTP status a server answers an Error with code with: 400
// bad_request, too_large and reload; 403 forbidden; 404 no_grant and
// not_found; 409 condition_failed; 503 busy; 500 any other.
func StatusOf(code string) int {
	switch code {
	case CodeBadRequest, CodeTooLarge, CodeReload:
		return http.StatusBadRequest
	case CodeForbidden:
		return http.StatusForbidden
	case CodeNoGrant, CodeNotFound:
		return http.StatusNotFound
	case CodeConditionFailed:
		return http.StatusConflict
	case CodeBusy:
		return http.StatusServiceUnavailable
	}
	return http.StatusInternalServerError
}

// CodeOf is the code a client reads from a refusal's status when its body is
// not an Error (a proxy's answer): 400 bad_request, 403 forbidden, 404
// no_grant, 409 condition_failed, 503 busy, "" any other.
func CodeOf(status int) string {
	switch status {
	case http.StatusBadRequest:
		return CodeBadRequest
	case http.StatusForbidden:
		return CodeForbidden
	case http.StatusNotFound:
		return CodeNoGrant
	case http.StatusConflict:
		return CodeConditionFailed
	case http.StatusServiceUnavailable:
		return CodeBusy
	}
	return ""
}
