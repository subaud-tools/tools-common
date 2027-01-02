package mermaidkit

import (
	"testing"

	"github.com/subaud-tools/tools-common/testenv"
)

// Every test package in this module runs its tests through testenv.Main.
func TestEveryPackageUsesTestenv(t *testing.T) {
	testenv.CheckEveryPackage(t, ".")
}
