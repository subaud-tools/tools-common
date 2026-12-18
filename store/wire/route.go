package wire

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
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
//     files/commit (FileCommitRequest, FileCommitResponse), files/get
//     (FileGetRequest, FileGetResponse) and ticket (TicketRequest,
//     TicketResponse); on a person scope, the collection ops too (see
//     Collection), and the approval and pointer ops (see SignedCall).
//   - A file's bytes never travel in these bodies: files/put answers a link
//     the client PUTs the bytes to (with the link's headers), then
//     files/commit checks what arrived and writes the pointer; files/get
//     answers the pointer and a link the client GETs the bytes from.
//   - Every call carries the header X-Billet: 1.
//   - A state refusal is always an Error body, with the status StatusOf its
//     code: 400 bad_request, 403 forbidden (a machine of another workspace),
//     404 not_found (also no grant, or an unknown workspace or tool), 409
//     condition_failed and moved (with Where), 410 reload (with From), 413
//     too_large, 503 busy (the
//     write lost the race for the scope's counter five times; nothing was
//     written). billet's guard in front of it answers its own 401 (sign in
//     again) and 403 (no X-Billet) as {"error": "..."}, not as an Error; a
//     client reads a code only from an Error body, and unavailable from a
//     bare 503 or 504 (CodeOf), after which a write may have been applied.
//   - The websocket opens at the TicketResponse's URL with the ticket as the
//     query parameter TicketParam. The server sends Push frames; a client
//     sends PingFrame inside the idle limit and the server answers with a Push
//     of type PushPong.
type StateOp string

// The state API's ops.
const (
	OpGet        StateOp = "get"
	OpQuery      StateOp = "query"
	OpWrite      StateOp = "write"
	OpChanges    StateOp = "changes"
	OpFilePut    StateOp = "files/put"
	OpFileCommit StateOp = "files/commit"
	OpFileGet    StateOp = "files/get"
	OpTicket     StateOp = "ticket"
)

// Values lists the ops.
func (StateOp) Values() []string {
	return []string{string(OpGet), string(OpQuery), string(OpWrite), string(OpChanges),
		string(OpFilePut), string(OpFileCommit), string(OpFileGet), string(OpTicket),
		string(OpCollectionGet), string(OpCollectionBegin), string(OpCollectionImport), string(OpCollectionDigest),
		string(OpCollectionFinish), string(OpCollectionTake), string(OpCollectionAbort),
		string(OpApprovalsList), string(OpApprovalsAdd), string(OpApprovalsRemove),
		string(OpPointerGet), string(OpPointerSet)}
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

// StatusOf is the HTTP status a server answers an Error with code with:
// 400 bad_request, 403 forbidden, no_shared_workspace and not_shared,
// 404 not_found, 409 condition_failed and moved, 410 reload, 413 too_large, 503 busy, and 500 any other.
func StatusOf(code string) int {
	switch code {
	case CodeBadRequest:
		return http.StatusBadRequest
	case CodeForbidden, CodeNoSharedWorkspace, CodeNotShared:
		return http.StatusForbidden
	case CodeNotFound:
		return http.StatusNotFound
	case CodeConditionFailed, CodeMoved:
		return http.StatusConflict
	case CodeReload:
		return http.StatusGone
	case CodeTooLarge:
		return http.StatusRequestEntityTooLarge
	case CodeBusy:
		return http.StatusServiceUnavailable
	}
	return http.StatusInternalServerError
}

// CodeOf is the code a client reads from a refusal whose body is not an
// Error: unavailable for a 503 or 504, which comes from the front (a
// gateway, a timeout) and may follow an applied write, and "" for any other
// status (billet's guard's 401 and 403 are not state errors). Only an
// Error body's busy code says nothing was written.
func CodeOf(status int) string {
	switch status {
	case http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return CodeUnavailable
	}
	return ""
}

// File paths: a path names a file within its tool's scope, and billet keeps
// the bytes at "state/<workspace>/<tool>/<path>", a key of at most
// MaxFilePathBytes bytes. A workspace name is at most MaxWorkspaceChars
// characters.
const (
	MaxFilePathBytes  = 1024
	MaxWorkspaceChars = 20
)

// maxFilePrefix is the longest "state/<workspace>/<tool>/" in bytes.
var maxFilePrefix = func() int {
	n := 0
	for _, t := range Tools {
		n = max(n, len(t))
	}
	return len("state/") + MaxWorkspaceChars + 1 + n + 1
}()

// CheckFilePath checks a file's path the same way on every backend:
// CodeBadRequest for a path that is empty, absolute, not valid UTF-8, has an
// empty, "." or ".." part, a backslash or a control character; CodeTooLarge
// when it is over MaxFilePathBytes with the longest "state/<workspace>/<tool>/"
// in front. It returns nil or a *Error.
func CheckFilePath(path string) error {
	bad := func(why string) error {
		return &Error{Code: CodeBadRequest, Message: fmt.Sprintf("file path %q %s", path, why)}
	}
	switch {
	case path == "":
		return bad("is empty")
	case strings.HasPrefix(path, "/"):
		return bad("is absolute: give it relative to the tool's files")
	case !utf8.ValidString(path):
		return bad("is not UTF-8")
	case strings.Contains(path, `\`):
		return bad("has a backslash: separate its parts with /")
	case strings.IndexFunc(path, unicode.IsControl) >= 0:
		return bad("has a control character")
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." {
			return bad("has an empty, . or .. part")
		}
	}
	if n := maxFilePrefix + len(path); n > MaxFilePathBytes {
		return &Error{Code: CodeTooLarge, Message: fmt.Sprintf("file path of %d bytes, at most %d", len(path), MaxFilePathBytes-maxFilePrefix)}
	}
	return nil
}
