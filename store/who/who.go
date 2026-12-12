// Package who answers who you are, the one name every tool gives the
// person at this computer.
package who

import (
	"context"
	"errors"
	"fmt"
	"os/user"
)

// Name is who you are: this computer's login, on every machine (on a
// billet workspace machine billet made the login the member's). git's
// user.name is not read. An error only when the OS gives no login.
func Name(_ context.Context) (string, error) {
	u, err := user.Current()
	if err != nil {
		return "", fmt.Errorf("no one to name: this computer's login can't be read: %w", err)
	}
	if u.Username == "" {
		return "", errors.New("no one to name: this computer's account has no login")
	}
	return u.Username, nil
}
