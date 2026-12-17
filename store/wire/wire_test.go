package wire_test

import (
	"slices"
	"testing"

	"github.com/subaud-tools/tools-common/store/wire"
)

// The tools that join a folder are diazo and muster: kempt keeps a person's
// collection, never a folder's state, so a join or an eject never waits on it.
func TestFolderToolsAreDiazoAndMuster(t *testing.T) {
	if want := []wire.Tool{wire.Diazo, wire.Muster}; !slices.Equal(wire.FolderTools, want) {
		t.Fatalf("FolderTools = %v, want %v", wire.FolderTools, want)
	}
	for _, tool := range wire.FolderTools {
		if !tool.Known() {
			t.Errorf("%s joins a folder but isn't on Tools", tool)
		}
	}
}
