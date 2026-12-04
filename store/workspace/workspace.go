// Package workspace names the workspace a folder is in, the one name cast
// (sessions <workspace>/<work>, sockets cast-<workspace>), muster, diazo
// and billet use for it.
package workspace

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/subaud-tools/tools-common/store/billet"
	"github.com/subaud-tools/tools-common/store/castroots"
)

// ErrNoWorkspace matches For's error for a folder no join and no cast
// roots line holds.
var ErrNoWorkspace = errors.New("the folder is in no workspace")

// For is folder's workspace: the workspace of the billet join whose folder
// holds it (billet.Joins.For: the longest, symlinks resolved), else the
// name cast's roots file gives it (castroots.Roots.NameFor). A relative
// folder is taken from the working directory. A folder in neither is an
// error matching ErrNoWorkspace; an unreadable join.json or roots file is
// returned as it is.
func For(folder string) (string, error) {
	js, err := billet.LoadJoins()
	if err != nil {
		return "", err
	}
	if j, ok := js.For(folder); ok {
		return j.Workspace, nil
	}
	abs, err := filepath.Abs(folder)
	if err != nil {
		return "", err
	}
	r, err := castroots.Load()
	if err != nil && !errors.Is(err, castroots.ErrNoRoots) {
		return "", err
	}
	if name, ok := r.NameFor(abs); ok {
		return name, nil
	}
	return "", fmt.Errorf("%s: %w: join it to a billet workspace, or name it in %s", abs, ErrNoWorkspace, castroots.Path())
}
