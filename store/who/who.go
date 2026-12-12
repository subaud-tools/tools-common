// Package who answers who you are, the one name every tool gives the
// person at this computer.
package who

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"os/user"
	"strings"

	"github.com/subaud-tools/tools-common/store/billet"
)

// Name is who you are: on a billet workspace machine (a join whose Folder
// is "/") this account's login, which billet made the member's; elsewhere
// git's global user.name, trimmed. An error names both when neither
// answers.
func Name(ctx context.Context) (string, error) {
	js, jerr := billet.LoadJoins()
	if jerr == nil {
		for _, j := range js {
			if j.Folder != "/" {
				continue
			}
			u, err := user.Current()
			if err != nil {
				return "", fmt.Errorf("on a billet workspace machine, who you are is this account's login: %w", err)
			}
			if u.Username != "" {
				return u.Username, nil
			}
			return "", errors.New("on a billet workspace machine, who you are is this account's login, and it has none")
		}
	}
	out, err := exec.CommandContext(ctx, "git", "config", "--global", "user.name").Output()
	if name := strings.TrimSpace(string(out)); err == nil && name != "" {
		return name, nil
	}
	if jerr != nil {
		return "", fmt.Errorf("no one to name: billet's joins can't be read (%w) and git config --global user.name gives no name", jerr)
	}
	return "", errors.New("no one to name: this is no billet workspace machine (no join at /) and git config --global user.name gives no name; set it with git config --global user.name <name>")
}
