package billet

import (
	"context"

	"net/http"
)

// unsigned is a machine's signer that adds nothing: the test server checks
// no signature.
func unsigned(context.Context, *http.Request, string) error { return nil }
