package tools

import "testing"

func TestCastNames(t *testing.T) {
	if CastName != "cast" || CastSocketPrefix != "cast-" || LegacySocketPrefix != "proj-" || CastSettingsDir != "cast" {
		t.Fatalf("names: %q %q %q %q", CastName, CastSocketPrefix, LegacySocketPrefix, CastSettingsDir)
	}
}

func TestCastSocketWorkspace(t *testing.T) {
	for _, c := range []struct {
		in        string
		workspace string
		ok        bool
	}{
		{"cast-tools-common", "tools-common", true},
		{"proj-tools-common", "tools-common", true},
		{"/private/tmp/tmux-501/cast-foo", "foo", true},
		{"/private/tmp/tmux-501/proj-foo", "foo", true},
		{"default", "", false},
		{"cast-", "", false},
		{"proj-", "", false},
		{"forecast-x", "", false},
		{"", "", false},
	} {
		p, ok := CastSocketWorkspace(c.in)
		if p != c.workspace || ok != c.ok {
			t.Errorf("CastSocketWorkspace(%q) = %q, %v; want %q, %v", c.in, p, ok, c.workspace, c.ok)
		}
	}
}
