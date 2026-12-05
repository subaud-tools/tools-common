package setupbundle_test

import (
	"os"
	"testing"

	"github.com/subaud-tools/tools-common/testenv"
)

// TestMain keeps the tests out of the machine's live setup (testenv).
func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }
