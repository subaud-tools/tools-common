package billet

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	tools "github.com/subaud-tools/tools-common"
	"github.com/subaud-tools/tools-common/store/wire"
)

// JoinSetting is the machine's join setting, join.json beside session.json
// in billet's config folder: the billet deployment and workspace every
// shared-state tool on the machine keeps its state in. With none, each tool
// keeps its own local database.
type JoinSetting struct {
	// Address is the deployment, as session.json stores it.
	Address string `json:"address"`
	// Workspace is the workspace the tools' state lives in.
	Workspace string `json:"workspace"`
	// Agent is billet-agent's state socket on a workspace machine, whose
	// calls the agent signs with the machine's role; "" signs as the person
	// signed in to Address.
	Agent string `json:"agent,omitempty"`
	// Ejecting says the machine is leaving billet: each tool in ToCopy
	// copies what is yours into a fresh local database on its next open and
	// takes itself off the list, and the setting goes with the last one.
	Ejecting bool        `json:"ejecting,omitempty"`
	ToCopy   []wire.Tool `json:"toCopy,omitempty"`
	// Joined is each tool that has opened its store in the workspace since
	// the machine joined, in the order they first did: the tools an eject
	// has to wait on. join.Open adds a tool the first time it opens.
	Joined []wire.Tool `json:"joined,omitempty"`
}

// joinPath is join.json's path.
func joinPath() string { return filepath.Join(tools.ConfigDir("billet"), "join.json") }

// LoadJoin reads the machine's join setting; false when it has none.
func LoadJoin() (JoinSetting, bool, error) {
	var j JoinSetting
	b, err := os.ReadFile(joinPath())
	if errors.Is(err, fs.ErrNotExist) {
		return j, false, nil
	}
	if err != nil {
		return j, false, err
	}
	if err := json.Unmarshal(b, &j); err != nil {
		return j, false, fmt.Errorf("read %s: %w", joinPath(), err)
	}
	return j, true, nil
}

// SaveJoin writes the machine's join setting, readable by this user alone.
func SaveJoin(j JoinSetting) error {
	if err := tools.EnsureDir(tools.ConfigDir("billet")); err != nil {
		return err
	}
	return SaveJoinAt(joinPath(), j)
}

// SaveJoinAt writes j to path, mode 0600, all at once: how billet-agent
// writes the service user's, in that user's config folder.
func SaveJoinAt(path string, j JoinSetting) error {
	b, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	return tools.WriteFileAtomic(path, append(b, '\n'), 0o600)
}

// ChangeJoin changes the machine's join setting under the lock
// DoneEjecting takes, so the two never lose each other's change: fn gets
// the setting (zero with joined false when there is none) and changes it in
// place; an error from fn writes nothing and is returned.
func ChangeJoin(fn func(j *JoinSetting, joined bool) error) error {
	unlock, err := lockJoin()
	if err != nil {
		return err
	}
	defer unlock()
	j, ok, err := LoadJoin()
	if err != nil {
		return err
	}
	if err := fn(&j, ok); err != nil {
		return err
	}
	return SaveJoinAt(joinPath(), j)
}

// DoneEjecting takes tool off the setting's list of tools still to copy,
// and removes the setting once the list is empty. Tools starting together
// take their turns, so none loses another's change.
func DoneEjecting(tool wire.Tool) error {
	unlock, err := lockJoin()
	if err != nil {
		return err
	}
	defer unlock()
	j, ok, err := LoadJoin()
	if err != nil || !ok {
		return err
	}
	j.ToCopy = slices.DeleteFunc(j.ToCopy, func(t wire.Tool) bool { return t == tool })
	if j.Ejecting && len(j.ToCopy) == 0 {
		if err := os.Remove(joinPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return SaveJoinAt(joinPath(), j)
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
