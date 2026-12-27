// Package toolkeys is the one place a person's keys are kept, the same for
// every tool: says where this machine keeps them and reads, writes and removes them
// there.
//
// On a billet workspace (billet-agent's secrets socket exists) the place is
// the person's billet vault, read from the socket; a workspace can't write
// the vault. On a laptop joined to billet (store/billet.LoadJoins has a
// join) it is the vault too, read with `billet secret NAME` and written with
// `billet secret set NAME`. Anywhere else it is creel's keys on this
// computer, one file, keys.env in creel's config folder.
//
// It never falls back from one place to another: a signed-out billet is an
// error saying to sign in to billet, not a read of keys.env. No value is
// ever in an error, a log line or a command's argv.
package toolkeys

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/subaud-tools/tools-common/store/billet"
)

// Place is where this machine keeps a person's keys.
type Place string

// The places.
const (
	// BilletVault is the person's billet vault.
	BilletVault Place = "billetVault"
	// ThisComputer is creel's keys on this computer.
	ThisComputer Place = "thisComputer"
)

// Values is every Place, for a generated wire union.
func (Place) Values() []string { return []string{string(BilletVault), string(ThisComputer)} }

// ErrNoWriteHere is Write or Remove on a billet workspace: only the person's laptop
// (or billet's own Secrets page) writes their vault.
var ErrNoWriteHere = errors.New("a secret can't be saved to your billet vault from a billet workspace: save it on billet's Secrets page or from your own device")

// errBadName is a name that isn't a key name. The name itself isn't quoted:
// a caller may have passed a value by mistake.
var errBadName = errors.New("a secret's name is letters, digits and underscores, not starting with a digit")

// where is this machine's kind: a billet workspace, a joined laptop, or
// neither.
type where int

const (
	local where = iota
	laptop
	workspace
)

func here() (where, error) {
	if _, err := os.Stat(secretsSocket); err == nil {
		return workspace, nil
	}
	joins, err := billet.LoadJoins()
	if err != nil {
		return local, fmt.Errorf("could not tell where your secrets are kept: %w", err)
	}
	if len(joins) > 0 {
		return laptop, nil
	}
	return local, nil
}

// Here is this machine's place: billetVault on a billet workspace (the
// secrets socket exists) or on a laptop with a billet join, else
// thisComputer.
func Here() (Place, error) {
	w, err := here()
	if err != nil {
		return "", err
	}
	if w == local {
		return ThisComputer, nil
	}
	return BilletVault, nil
}

// Read is the caller's own key name: ok false when it isn't set. Never a
// value in an error.
func Read(ctx context.Context, name string) (value string, ok bool, err error) {
	if !Name(name) {
		return "", false, errBadName
	}
	w, err := here()
	if err != nil {
		return "", false, err
	}
	switch w {
	case workspace:
		return readVault(ctx, name, "")
	case laptop:
		return billetSecret(ctx, name)
	default:
		return readFile(keysPath(), name)
	}
}

// ReadFor is member login's key name on a billet workspace, for the service
// user's shared serve alone (the socket's person= read). Anywhere else it is
// an error: a laptop reads only its own person's keys.
func ReadFor(ctx context.Context, name, login string) (string, bool, error) {
	if !Name(name) {
		return "", false, errBadName
	}
	if login == "" {
		return "", false, errors.New("reading another person's secret needs their login")
	}
	if _, err := os.Stat(secretsSocket); err != nil {
		return "", false, fmt.Errorf("%s can be read for %s only on a billet workspace", name, login)
	}
	return readVault(ctx, name, login)
}

// Write saves the caller's own key name at Here(): `billet secret set` on a
// joined laptop, keys.env without billet. ErrNoWriteHere on a billet
// workspace.
func Write(ctx context.Context, name, value string) error {
	if !Name(name) {
		return errBadName
	}
	w, err := here()
	if err != nil {
		return err
	}
	switch w {
	case workspace:
		return ErrNoWriteHere
	case laptop:
		return billetSecretSet(ctx, name, value)
	default:
		return writeFile(keysPath(), name, value)
	}
}

// Remove deletes the caller's own key name at Here(): `billet secret remove
// NAME` on a joined laptop, its line in keys.env without billet. removed is
// false when name wasn't there. ErrNoWriteHere on a billet workspace.
func Remove(ctx context.Context, name string) (removed bool, err error) {
	if !Name(name) {
		return false, errBadName
	}
	w, err := here()
	if err != nil {
		return false, err
	}
	switch w {
	case workspace:
		return false, ErrNoWriteHere
	case laptop:
		return billetSecretRemove(ctx, name)
	default:
		return removeFile(keysPath(), name)
	}
}

// Line is the words a page shows for where name is kept.
func Line(p Place, name string) string {
	if p == BilletVault {
		return "in your billet vault as " + name
	}
	return "in creel on this device as " + name
}

// Name is a valid key name: letters, digits and underscores, not starting
// with a digit (billet's and creel's rule).
func Name(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		alpha := r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')
		digit := r >= '0' && r <= '9'
		if !alpha && (i == 0 || !digit) {
			return false
		}
	}
	return true
}
