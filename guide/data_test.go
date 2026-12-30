package guide

import (
	"slices"
	"strings"
	"testing"
)

// The Guide tab's data lists only installed tools, always with the tool
// you're in, core first, each with its public guide page where one exists.
func TestDataListsInstalledTools(t *testing.T) {
	installed := map[string]bool{"galley": true, "kempt": true, "sift": true}
	d, err := Data("diazo", func(name string) bool { return installed[name] })
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range d.Tools {
		got = append(got, x.Name)
	}
	if want := []string{"diazo", "galley", "kempt", "sift"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
		t.Fatalf("tools %v, want %v", got, want)
	}
	if d.Tool != "diazo" || d.Family != "https://subaud.tools" || d.Fit == "" {
		t.Fatalf("%+v", d)
	}
	if d.Tools[1].Guide != "https://galley.subaud.tools/guide/" || d.Tools[0].Guide != "" {
		t.Errorf("guide pages: %q %q", d.Tools[1].Guide, d.Tools[0].Guide)
	}
	if !d.Tools[0].Core || d.Tools[3].Core || len(d.Tools[0].Asks) == 0 || d.Tools[0].Pointers == "" {
		t.Errorf("sections: %+v", d.Tools)
	}
	if d, _ := Data("not-a-tool", func(string) bool { return false }); len(d.Tools) != 0 || d.Tool != "" {
		t.Errorf("an unknown tool: %+v", d)
	}
}

// The extras are casebook, muda, sift, imprint and cull; the flag reaches the
// Guide data, and the page on how the tools fit together, which everybody
// reads, names none of them.
func TestExtraTools(t *testing.T) {
	d, err := Data("diazo", func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range d.Tools {
		want := slices.Contains([]string{"casebook", "muda", "sift", "imprint", "cull"}, x.Name)
		if x.Extra != want {
			t.Errorf("%s: extra %v in the Guide data, want %v", x.Name, x.Extra, want)
		}
		if x.Extra && slices.Contains(Named(d.Fit), x.Name) {
			t.Errorf("fit.md names %s, which most people don't have", x.Name)
		}
	}
}

// The beta tools are exactly casebook, sift, cull and muda: a change to the
// list is a reviewed one-line diff here, and the flag reaches the Guide data.
func TestBetaTools(t *testing.T) {
	tl, err := Tools()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range tl {
		if x.Beta {
			got = append(got, x.Name)
		}
	}
	slices.Sort(got)
	if want := []string{"casebook", "cull", "muda", "sift"}; !slices.Equal(got, want) {
		t.Fatalf("beta tools %v, want %v", got, want)
	}
	d, err := Data("sift", func(name string) bool { return name == "diazo" })
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range d.Tools {
		if x.Beta != (x.Name == "sift") {
			t.Errorf("%s: beta %v in the Guide data", x.Name, x.Beta)
		}
	}
}

// The definitions reach every tool's Guide: one text, with its title.
func TestWordsIsInTheData(t *testing.T) {
	d, err := Data("diazo", func(string) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(d.Words, "# The words\n") {
		t.Fatalf("Words starts %.40q", d.Words)
	}
}
