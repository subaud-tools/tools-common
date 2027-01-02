package splitpage

import (
	"errors"
	"testing"

	"github.com/subaud-tools/tools-common/localweb"
)

// A tab, which stands beside the terminal and may type into it, holds our own
// tools' pages and nothing else: one on this computer, or on a hosted workspace
// one of its tools' public pages. Neither a new tab nor one that moves takes
// another address.
func TestATabHoldsOnlyOurOwnPages(t *testing.T) {
	const local, public = "http://127.0.0.1:4001/", "https://diazo.ws.example.com/plan/x"
	others := []string{
		"https://example.com/",
		"http://example.com:4001/",
		"https://127.0.0.1:4001/",
		"http://127.0.0.1/",
		"http://u@127.0.0.1:4001/",
		"http://127.0.0.1.example.com:4001/",
		"javascript:alert(1)",
		"https://diazo.xws.example.com/",
		"https://diazo.ws.example.com.evil.example/",
		"https://diazo.ws.example.com:8443/",
		"http://diazo.ws.example.com/",
	}
	for domain, refused := range map[string][]string{"": append([]string{public}, others...), "ws.example.com": others} {
		t.Setenv(localweb.PublicDomainEnv, domain)
		tabs := NewTabs()
		// Each has a title: a tab with none asks its page for one.
		l, err := tabs.Open(OpenRequest{Session: "s", Address: local, Title: "Ours"})
		if err != nil {
			t.Fatal(err)
		}
		ours := l.Tabs[0].ID
		for _, address := range refused {
			if _, err := tabs.Open(OpenRequest{Session: "s", Address: address, Title: "x"}); !errors.Is(err, ErrNotLocal) {
				t.Errorf("domain %q: a tab opened at %s: %v", domain, address, err)
			}
			if _, err := tabs.Replace("s", ours, address); !errors.Is(err, ErrNotLocal) {
				t.Errorf("domain %q: a tab moved to %s: %v", domain, address, err)
			}
		}
		if domain != "" {
			if _, err := tabs.Replace("s", ours, public); err != nil {
				t.Errorf("a tab can't hold the workspace's own %s: %v", public, err)
			}
		}
	}
}
