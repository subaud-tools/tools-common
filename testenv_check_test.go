package tools

import (
	"testing"

	"github.com/subaud-tools/tools-common/testenv"
)

// Every test package in the root module runs its tests through testenv.Main,
// so none reaches the machine's live setup. The separate modules (store,
// sqlitedb, mermaidkit, threadstore) have their own go.mod, and each has this
// check of its own.
func TestEveryPackageUsesTestenv(t *testing.T) {
	testenv.CheckEveryPackage(t, ".")
}
