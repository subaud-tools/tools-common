package billet

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	tools "github.com/subaud-tools/tools-common"
	"github.com/subaud-tools/tools-common/store/wire"
)

// Join is one billet workspace this machine follows, an entry of join.json
// beside session.json in billet's config folder: the deployment and
// workspace every shared-state tool keeps the state of Folder in. A folder
// in no join keeps each tool's own local database.
type Join struct {
	// Address is the deployment, as session.json stores it.
	Address string `json:"address"`
	// Workspace is the workspace the tools' state lives in. It names the
	// join: a machine follows a workspace once.
	Workspace string `json:"workspace"`
	// Folder is the folder on this machine whose state is the workspace's,
	// with every folder inside it: an absolute path, "/" on a workspace
	// machine.
	Folder string `json:"folder"`
	// Agent is billet-agent's state socket on a workspace machine, whose
	// calls the agent signs with the machine's role; "" signs as the person
	// signed in to Address.
	Agent string `json:"agent,omitempty"`
	// Ejecting says the machine is leaving the workspace: each tool in
	// ToCopy copies what is yours into a local database on its next open
	// and takes itself off the list, and the join goes with the last one.
	Ejecting bool        `json:"ejecting,omitempty"`
	ToCopy   []wire.Tool `json:"toCopy,omitempty"`
	// Joined is each tool that has opened its store in the workspace since
	// the machine joined it, in the order they first did: the tools an
	// eject has to wait on. join.Open adds a tool the first time it opens.
	Joined []wire.Tool `json:"joined,omitempty"`
}

// Joins is every workspace the machine follows, as join.json holds them.
type Joins []Join

// joinFile is join.json: {"joins": [...]}. A file billet wrote before
// several joins holds one join's fields at the top instead (oldJoin).
type joinFile struct {
	Joins Joins `json:"joins"`
}

// oldJoin is join.json's single form.
type oldJoin struct {
	Address   string      `json:"address"`
	Workspace string      `json:"workspace"`
	Agent     string      `json:"agent,omitempty"`
	Ejecting  bool        `json:"ejecting,omitempty"`
	ToCopy    []wire.Tool `json:"toCopy,omitempty"`
	Joined    []wire.Tool `json:"joined,omitempty"`
}

// For is the join whose folder holds folder (the folder itself or one
// inside it), the one with the longest folder when several do; false when
// none does. A relative folder is taken from the working directory, and
// symlinks are resolved on both sides.
func (js Joins) For(folder string) (Join, bool) {
	at, err := resolveFolder(folder)
	original := at
	if errors.Is(err, fs.ErrNotExist) {
		// Only a missing child inherits the resolved parent, not a dangling link.
		if _, err := os.Lstat(at); errors.Is(err, fs.ErrNotExist) {
			if parent, err := filepath.EvalSymlinks(filepath.Dir(at)); err == nil {
				at = filepath.Join(parent, filepath.Base(at))
			}
		}
	}
	best, found := Join{}, false
	for _, j := range js {
		f, err := resolveFolder(j.Folder)
		candidate := at
		if errors.Is(err, fs.ErrNotExist) {
			// An absent join still uses its original spelling. Compare like with like.
			candidate = original
		}
		if within(candidate, f) && (!found || len(f) > len(cleanFolder(best.Folder))) {
			best, found = j, true
		}
	}
	return best, found
}

// Overlaps is a join whose folder a join at folder would sit inside, or
// around, or share; false when folder is beside every join's. A caller
// changing a join's folder asks it of the other joins.
func (js Joins) Overlaps(folder string) (Join, bool) {
	at := cleanFolder(folder)
	for _, j := range js {
		f := cleanFolder(j.Folder)
		if within(at, f) || within(f, at) {
			return j, true
		}
	}
	return Join{}, false
}

// cleanFolder is folder absolute and cleaned, with a leading ~ for home,
// and its symlinks resolved; a folder that doesn't exist is left as it is
// cleaned.
func cleanFolder(folder string) string {
	path, _ := resolveFolder(folder)
	return path
}

// resolveFolder returns the cleaned path even when resolving symlinks fails.
func resolveFolder(folder string) (string, error) {
	if folder == "~" || strings.HasPrefix(folder, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			folder = filepath.Join(home, folder[1:])
		}
	}
	abs, err := filepath.Abs(folder)
	if err != nil {
		abs = filepath.Clean(folder)
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return abs, err
	}
	return real, nil
}

// within says the cleaned folder at is parent or inside it.
func within(at, parent string) bool {
	if parent == string(filepath.Separator) || at == parent {
		return true
	}
	return strings.HasPrefix(at, parent+string(filepath.Separator))
}

// joinPath is join.json's path.
func joinPath() string { return filepath.Join(tools.ConfigDir("billet"), "join.json") }

// LoadJoins reads the machine's joins; none when there is no join.json.
// The single form billet wrote before reads as one join whose folder is
// ~/<workspace>, or "/" when it names billet-agent's socket (a workspace
// machine). A join, in either form, with no address or no workspace is
// refused, as is one in the list with no folder.
func LoadJoins() (Joins, error) {
	b, err := os.ReadFile(joinPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		return nil, fmt.Errorf("read %s: %w", joinPath(), err)
	}
	if _, ok := top["joins"]; ok {
		var f joinFile
		if err := json.Unmarshal(b, &f); err != nil {
			return nil, fmt.Errorf("read %s: %w", joinPath(), err)
		}
		for _, j := range f.Joins {
			if err := named(j.Address, j.Workspace); err != nil {
				return nil, err
			}
			if j.Folder == "" {
				return nil, fmt.Errorf("read %s: the join of workspace %q has no folder: join it again with billet join %s --folder <dir>", joinPath(), j.Workspace, j.Workspace)
			}
		}
		return f.Joins, nil
	}
	var o oldJoin
	if err := json.Unmarshal(b, &o); err != nil {
		return nil, fmt.Errorf("read %s: %w", joinPath(), err)
	}
	if err := named(o.Address, o.Workspace); err != nil {
		return nil, err
	}
	folder := "/"
	if o.Agent == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("read %s: the folder of %s is ~/%s: %w", joinPath(), o.Workspace, o.Workspace, err)
		}
		folder = filepath.Join(home, o.Workspace)
	}
	return Joins{{
		Address: o.Address, Workspace: o.Workspace, Folder: folder, Agent: o.Agent,
		Ejecting: o.Ejecting, ToCopy: o.ToCopy, Joined: o.Joined,
	}}, nil
}

// named refuses a join with no deployment or no workspace: an old store
// that rewrote join.json's new form leaves exactly that, and opening it as
// a join, or as none, would put the tool's writes where billet never gets
// them.
func named(address, workspace string) error {
	if address == "" || workspace == "" {
		return fmt.Errorf("read %s: a join names no workspace (address %q, workspace %q): join it again with billet join <workspace>", joinPath(), address, workspace)
	}
	return nil
}

// SaveJoins writes the machine's joins, readable by this user alone.
func SaveJoins(js Joins) error {
	if err := tools.EnsureDir(tools.ConfigDir("billet")); err != nil {
		return err
	}
	return SaveJoinsAt(joinPath(), js)
}

// SaveJoinsAt writes js to path, mode 0600, all at once: how billet-agent
// writes the service user's, in that user's config folder.
func SaveJoinsAt(path string, js Joins) error {
	if js == nil {
		js = Joins{}
	}
	b, err := json.MarshalIndent(joinFile{Joins: js}, "", "  ")
	if err != nil {
		return err
	}
	return tools.WriteFileAtomic(path, append(b, '\n'), 0o600)
}

// ChangeJoins changes the machine's joins under the lock DoneEjecting
// takes, so the two never lose each other's change: fn gets the joins
// (none when there is no join.json) and changes them in place; an error
// from fn writes nothing and is returned. Left with no join, join.json is
// removed.
func ChangeJoins(fn func(js *Joins) error) error {
	unlock, err := lockJoin()
	if err != nil {
		return err
	}
	defer unlock()
	js, err := LoadJoins()
	if err != nil {
		return err
	}
	if err := fn(&js); err != nil {
		return err
	}
	return writeJoins(js)
}

// writeJoins writes js, or removes join.json when js is empty; under the lock.
func writeJoins(js Joins) error {
	if len(js) == 0 {
		if err := os.Remove(joinPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return SaveJoinsAt(joinPath(), js)
}

// DoneEjecting takes tool off the list of tools still to copy of
// workspace's join, and removes that join once it is ejecting and the list
// is empty; every other join stays as it is. Tools starting together take
// their turns, so none loses another's change.
func DoneEjecting(workspace string, tool wire.Tool) error {
	return ChangeJoins(func(js *Joins) error {
		i := slices.IndexFunc(*js, func(j Join) bool { return j.Workspace == workspace })
		if i < 0 {
			return nil
		}
		j := &(*js)[i]
		j.ToCopy = slices.DeleteFunc(j.ToCopy, func(t wire.Tool) bool { return t == tool })
		if j.Ejecting && len(j.ToCopy) == 0 {
			*js = slices.Delete(*js, i, i+1)
		}
		return nil
	})
}

// lockJoin holds join.json's lock file until the returned func is called.
func lockJoin() (func(), error) {
	if err := tools.EnsureDir(tools.ConfigDir("billet")); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(joinPath()+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
