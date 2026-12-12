package setupcheck

import (
	"fmt"
	"strings"
)

// Line is the one line every reader shows for c: "set up as its config
// says", "at next run", or what isn't as the config says, each kind once in
// the order changed, missing, problem, to apply, held, joined by " · ".
func Line(c Check) string {
	switch {
	case c.State == NotChecked:
		return "at next run"
	case len(c.Items) == 0:
		return "set up as its config says"
	}
	var changed, missing, problems, toApply []Item
	var held []string
	for _, it := range c.Items {
		switch it.Kind {
		case Changed:
			changed = append(changed, it)
		case Missing:
			missing = append(missing, it)
		case Problem:
			problems = append(problems, it)
		case ToApply:
			toApply = append(toApply, it)
		case Held:
			held = append(held, it.Layer+"'s update held back")
		}
	}
	var parts []string
	if n := len(changed); n > 0 {
		parts = append(parts, fmt.Sprintf("%d changed here", n))
	}
	switch n := len(missing); {
	case n == 1 && missing[0].What != "":
		parts = append(parts, missing[0].What+" missing")
	case n > 0:
		parts = append(parts, fmt.Sprintf("%d missing", n))
	}
	if n := len(problems); n > 0 {
		parts = append(parts, plural(n, "problem"))
	}
	if n := len(toApply); n > 0 {
		parts = append(parts, fmt.Sprintf("%d to apply", n))
	}
	parts = append(parts, held...)
	return strings.Join(parts, " · ")
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
