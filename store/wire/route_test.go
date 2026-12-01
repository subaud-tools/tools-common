package wire

import (
	"net/http"
	"testing"
)

func TestStatePathNamesTheScopeAndTheOp(t *testing.T) {
	for op, want := range map[StateOp]string{
		OpGet:     "/api/state/ws-1/diazo/get",
		OpQuery:   "/api/state/ws-1/diazo/query",
		OpWrite:   "/api/state/ws-1/diazo/write",
		OpChanges: "/api/state/ws-1/diazo/changes",
		OpFilePut: "/api/state/ws-1/diazo/files/put",
		OpFileGet: "/api/state/ws-1/diazo/files/get",
		OpTicket:  "/api/state/ws-1/diazo/ticket",
	} {
		if got := StatePath("ws-1", Diazo, op); got != want {
			t.Errorf("StatePath(%s) = %q, want %q", op, got, want)
		}
	}
	if got := StatePath("a/b c", Muster, OpGet); got != "/api/state/a%2Fb%20c/muster/get" {
		t.Errorf("a workspace with a slash and a space = %q", got)
	}
}

// Every code a server answers has the agreed status, and a client reading a
// refusal with no wire.Error body gets the code back from the status.
func TestStatusAndCodeAgree(t *testing.T) {
	for code, status := range map[string]int{
		CodeBadRequest:      http.StatusBadRequest,
		CodeTooLarge:        http.StatusBadRequest,
		CodeReload:          http.StatusBadRequest,
		CodeNoGrant:         http.StatusNotFound,
		CodeForbidden:       http.StatusForbidden,
		CodeConditionFailed: http.StatusConflict,
		CodeBusy:            http.StatusServiceUnavailable,
	} {
		if got := StatusOf(code); got != status {
			t.Errorf("StatusOf(%s) = %d, want %d", code, got, status)
		}
	}
	for status, code := range map[int]string{
		http.StatusBadRequest:         CodeBadRequest,
		http.StatusNotFound:           CodeNoGrant,
		http.StatusForbidden:          CodeForbidden,
		http.StatusConflict:           CodeConditionFailed,
		http.StatusServiceUnavailable: CodeBusy,
		http.StatusBadGateway:         "",
	} {
		if got := CodeOf(status); got != code {
			t.Errorf("CodeOf(%d) = %q, want %q", status, got, code)
		}
	}
}
