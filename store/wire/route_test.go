package wire

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestStatePathNamesTheScopeAndTheOp(t *testing.T) {
	for op, want := range map[StateOp]string{
		OpGet:        "/api/state/ws-1/diazo/get",
		OpQuery:      "/api/state/ws-1/diazo/query",
		OpWrite:      "/api/state/ws-1/diazo/write",
		OpChanges:    "/api/state/ws-1/diazo/changes",
		OpFilePut:    "/api/state/ws-1/diazo/files/put",
		OpFileGet:    "/api/state/ws-1/diazo/files/get",
		OpFileCommit: "/api/state/ws-1/diazo/files/commit",
		OpTicket:     "/api/state/ws-1/diazo/ticket",
		// The handoff's ops, on a person's scope as on any other.
		OpCollectionGet:    "/api/state/ws-1/diazo/collection/get",
		OpCollectionBegin:  "/api/state/ws-1/diazo/collection/begin",
		OpCollectionImport: "/api/state/ws-1/diazo/collection/import",
		OpCollectionDigest: "/api/state/ws-1/diazo/collection/digest",
		OpCollectionFinish: "/api/state/ws-1/diazo/collection/finish",
		OpCollectionTake:   "/api/state/ws-1/diazo/collection/take",
		OpCollectionAbort:  "/api/state/ws-1/diazo/collection/abort",
	} {
		if got := StatePath("ws-1", Diazo, op); got != want {
			t.Errorf("StatePath(%s) = %q, want %q", op, got, want)
		}
	}
	if got := StatePath("a/b c", Muster, OpGet); got != "/api/state/a%2Fb%20c/muster/get" {
		t.Errorf("a workspace with a slash and a space = %q", got)
	}
}

// Every code a server answers has billet's status, and a refusal with no
// code in its body is unavailable when it is a 503 or 504, and nothing else:
// only a body's busy code says nothing was written.
func TestStatusAndCodeAgree(t *testing.T) {
	for code, status := range map[string]int{
		CodeBadRequest:      http.StatusBadRequest,
		CodeNotFound:        http.StatusNotFound,
		CodeForbidden:       http.StatusForbidden,
		CodeConditionFailed: http.StatusConflict,
		CodeReload:          http.StatusGone,
		CodeTooLarge:        http.StatusRequestEntityTooLarge,
		CodeBusy:            http.StatusServiceUnavailable,
		"internal":          http.StatusInternalServerError,
	} {
		if got := StatusOf(code); got != status {
			t.Errorf("StatusOf(%s) = %d, want %d", code, got, status)
		}
	}
	for status, code := range map[int]string{
		http.StatusServiceUnavailable: CodeUnavailable,
		http.StatusGatewayTimeout:     CodeUnavailable,
		http.StatusForbidden:          "",
		http.StatusUnauthorized:       "",
		http.StatusNotFound:           "",
		http.StatusBadGateway:         "",
	} {
		if got := CodeOf(status); got != code {
			t.Errorf("CodeOf(%d) = %q, want %q", status, got, code)
		}
	}
}

func TestCheckFilePath(t *testing.T) {
	// The longest prefix: "state/" + a 20-character workspace + "/" + the
	// longest tool + "/".
	longestTool := 0
	for _, tl := range Tools {
		longestTool = max(longestTool, len(tl))
	}
	room := MaxFilePathBytes - len("state/") - MaxWorkspaceChars - 1 - longestTool - 1
	for _, ok := range []string{"a", "plans/1-store.md", "a/b/c.txt", "é/ü.md", strings.Repeat("x", room)} {
		if err := CheckFilePath(ok); err != nil {
			t.Errorf("CheckFilePath(%.40q) = %v, want nil", ok, err)
		}
	}
	for p, code := range map[string]string{
		"":                          CodeBadRequest,
		"/abs":                      CodeBadRequest,
		"a//b":                      CodeBadRequest,
		"a/":                        CodeBadRequest,
		"./a":                       CodeBadRequest,
		"a/./b":                     CodeBadRequest,
		"..":                        CodeBadRequest,
		"a/../b":                    CodeBadRequest,
		`a\b`:                       CodeBadRequest,
		"a\nb":                      CodeBadRequest,
		"a\x00b":                    CodeBadRequest,
		"a\x7fb":                    CodeBadRequest,
		"a\u0085b":                  CodeBadRequest,
		"a\xffb":                    CodeBadRequest,
		strings.Repeat("x", room+1): CodeTooLarge,
	} {
		err := CheckFilePath(p)
		if !errors.Is(err, &Error{Code: code}) {
			t.Errorf("CheckFilePath(%.40q) = %v, want %s", p, err, code)
		}
	}
}
