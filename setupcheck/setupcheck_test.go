package setupcheck

import "testing"

func items(k Kind, n int) []Item {
	out := make([]Item, n)
	for i := range out {
		out[i] = Item{Kind: k}
	}
	return out
}

func TestLine(t *testing.T) {
	cases := []struct {
		name string
		c    Check
		want string
	}{
		{"as config", Check{State: AsConfig}, "set up as its config says"},
		{"not checked", Check{State: NotChecked}, "at next run"},
		{"three changed", Check{State: Differs, Items: items(Changed, 3)}, "3 changed here"},
		{"one changed", Check{State: Differs, Items: items(Changed, 1)}, "1 changed here"},
		{"one missing", Check{State: Differs, Items: []Item{{Kind: Missing, What: "galley server"}}}, "galley server missing"},
		{"two missing", Check{State: Differs, Items: items(Missing, 2)}, "2 missing"},
		{"changed and a problem", Check{State: Differs, Items: append(items(Changed, 2), Item{Kind: Problem})}, "2 changed here · 1 problem"},
		{"to apply and held", Check{State: Differs, Items: []Item{{Kind: ToApply}, {Kind: Held, Layer: "starter"}}}, "1 to apply · starter's update held back"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Line(tc.c); got != tc.want {
				t.Fatalf("Line = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestStateFor(t *testing.T) {
	if got := StateFor(nil); got != AsConfig {
		t.Fatalf("StateFor(nil) = %q, want %q", got, AsConfig)
	}
	if got := StateFor(items(Problem, 1)); got != Differs {
		t.Fatalf("StateFor(one problem) = %q, want %q", got, Differs)
	}
}
