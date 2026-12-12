package pageserve

// The ⚙ address: every serve's way to kempt's Layers with a tool's settings
// picked, so no tool knows kempt's port.

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
)

// SettingsPath is the ⚙ Settings row's address on every serve:
// frame({ settings: { href: SettingsPath + '?of=<section>' } }). It is under
// /api/ because only /api/ takes the token (the page's cookie), and an
// address that starts a process must not answer any site that links to it.
const SettingsPath = "/api/kit/settings"

// startKempt ensures kempt's serve; a seam for the tests.
var startKempt = func() (Entry, error) { return StartTool("kempt") }

// plainSection is a section's name: lower-case letters, digits and hyphens.
var plainSection = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// SettingsAddress is kempt's page at Layers with the Settings filter and
// section picked: kempt's serve, started as every channel starts a tool's
// (StartTool), its URL plus "#layers?filter=settings&of=" and section.
// A section that isn't a plain name (lower-case letters, digits, hyphens)
// is refused, so nothing needs escaping.
func SettingsAddress(section string) (string, error) {
	if !plainSection.MatchString(section) {
		return "", fmt.Errorf("%w: %q", errNotASection, section)
	}
	e, err := startKempt()
	if err != nil {
		return "", fmt.Errorf("kempt's page did not start: %w", err)
	}
	return e.URL + "#layers?filter=settings&of=" + section, nil
}

var errNotASection = errors.New("not a section name")

// settingsHandler is GET SettingsPath?of=<section>: 303 to SettingsAddress,
// 400 for a section that isn't a plain name, 502 when kempt can't start.
func settingsHandler(w http.ResponseWriter, r *http.Request) {
	section := r.URL.Query().Get("of")
	if !plainSection.MatchString(section) {
		http.Error(w, fmt.Sprintf("%q is not a section name", section), http.StatusBadRequest)
		return
	}
	to, err := SettingsAddress(section)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	// kempt's entry URL is on its own port with its own ?t=: its server
	// trades the token for its cookie and keeps the fragment across its
	// redirect, so the browser lands signed in at Layers.
	//nolint:gosec // G710: to is kempt's own entry URL; the section is checked to be a plain name
	http.Redirect(w, r, to, http.StatusSeeOther)
}
