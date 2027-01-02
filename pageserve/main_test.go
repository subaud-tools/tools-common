package pageserve

import (
	"os"
	"testing"

	"github.com/subaud-tools/tools-common/testenv"
)

// TestMain gives the package's tests a home of their own (testenv). A channel
// refreshes its skill in every harness installed under $HOME (skills.Refresh),
// so a test run on a machine with the tool's skill installed rewrote the real
// Claude Code and Codex copies with the test's stub. testenv moves HOME and
// drops the settings that name a harness's folder.
func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }
