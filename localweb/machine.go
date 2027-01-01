package localweb

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	tools "github.com/subaud-tools/tools-common"
)

// Machine is machine.json: the addresses a person's own machine serves its
// tools' pages at, to their other devices. billet writes it. With no file, as
// on every device that isn't set up for this, pages are on 127.0.0.1 only. It
// is a file and not an environment variable because agents, terminals and
// services start the tools, and they share no environment.
type Machine struct {
	V       int           `json:"v"`       // 1
	Name    string        `json:"name"`    // what the pages call the machine
	Home    string        `json:"home"`    // the origin of the machine's home page
	Tools   []MachineTool `json:"tools"`   // in the order the bar lists them
	Designs []string      `json:"designs"` // the origins kept for galley's open designs
}

// MachineTool is one tool's page on the machine: https://host or
// https://host:port.
type MachineTool struct {
	Name   string `json:"name"`
	Origin string `json:"origin"`
	// Hidden leaves the tool out of the bar's list. Its address stays as it is.
	Hidden bool `json:"hidden,omitempty"`
}

// machineV is the one version of machine.json this build reads.
const machineV = 1

// MachineFile is machine.json's path, in the subaud config folder.
func MachineFile() string { return filepath.Join(tools.ConfigDir("subaud"), "machine.json") }

// OwnMachine is the machine's addresses from MachineFile, read on each call,
// its origins in lower case and without :443. It is false on billet
// (PublicDomain set, which wins), and when the file is missing, unreadable, of
// another version or holds an origin that isn't https://host[:port].
func OwnMachine() (Machine, bool) {
	if PublicDomain() != "" {
		return Machine{}, false
	}
	b, err := os.ReadFile(MachineFile())
	if err != nil {
		return Machine{}, false
	}
	var m Machine
	if json.Unmarshal(b, &m) != nil {
		return Machine{}, false
	}
	if m, err = m.checked(); err != nil {
		return Machine{}, false
	}
	return m, true
}

// WriteMachine writes m to MachineFile (0600), refusing what OwnMachine would
// not read. Restart the running tools after it: each advertises the address it
// started with, and knows the others' from the file.
func WriteMachine(m Machine) error {
	m, err := m.checked()
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return tools.WriteFileAtomic(MachineFile(), append(b, '\n'), 0o600)
}

// RemoveMachine removes MachineFile; a missing one is no error. Restart the
// running tools after it, as after WriteMachine.
func RemoveMachine() error {
	if err := os.Remove(MachineFile()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// checked is m with each origin as machineOrigin gives it, or why m can't be
// used.
func (m Machine) checked() (Machine, error) {
	if m.V != machineV {
		return Machine{}, fmt.Errorf("localweb: machine.json is version %d, want %d", m.V, machineV)
	}
	bad := func(what, origin string) (Machine, error) {
		return Machine{}, fmt.Errorf("localweb: %s's address %q is not https://host or https://host:port", what, origin)
	}
	var ok bool
	home := m.Home
	if m.Home, ok = machineOrigin(home); !ok {
		return bad("the home page", home)
	}
	m.Tools = append([]MachineTool(nil), m.Tools...)
	for i, t := range m.Tools {
		if m.Tools[i].Origin, ok = machineOrigin(t.Origin); !ok {
			return bad(t.Name, t.Origin)
		}
	}
	m.Designs = append([]string(nil), m.Designs...)
	for i, d := range m.Designs {
		if m.Designs[i], ok = machineOrigin(d); !ok {
			return bad("a design", d)
		}
	}
	return m, nil
}

// machineOrigin is origin in lower case and without :443, when it is
// https://host or https://host:port and nothing more.
func machineOrigin(origin string) (string, bool) {
	u, err := url.Parse(origin)
	if err != nil || !strings.EqualFold(origin, "https://"+u.Host) {
		return "", false
	}
	return httpsOrigin(u)
}

// httpsOrigin is the origin of the page at u, in lower case and without :443:
// false unless u is https on a DNS name or an IPv4 address, with no
// credentials and no malformed port.
func httpsOrigin(u *url.URL) (string, bool) {
	if u.Scheme != "https" || u.User != nil || strings.HasSuffix(u.Host, ":") {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	for _, l := range strings.Split(host, ".") {
		if !label.MatchString(l) {
			return "", false
		}
	}
	port := u.Port()
	if port == "" || port == "443" {
		return "https://" + host, true
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
		return "", false
	}
	return "https://" + host + ":" + port, true
}

// AwayHeader marks a request from any device but the machine itself: the
// program in front of the tools on a person's own machine adds it. It only
// hides buttons that would open a window on the machine's own screen, and
// grants nothing.
const AwayHeader = "X-Subaud-Away"

// Away says whether r came from another device (AwayHeader is 1).
func Away(r *http.Request) bool { return r.Header.Get(AwayHeader) == "1" }
