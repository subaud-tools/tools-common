package localweb

import (
	"os"
	"testing"

	"github.com/subaud-tools/tools-common/testenv"
)

// TestMain keeps the tests out of the machine's live setup (testenv), which
// also keeps every test's state under a temp folder, so no test can write the
// real ~/.local/state.
func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }
