package pageserve

import (
	"testing"
)

// tempLive is galley's live directory in a temporary folder.
func tempLive(t *testing.T) (Live, string) {
	t.Helper()
	dir := t.TempDir()
	return Live{Tool: "galley", Dir: dir}, dir
}
