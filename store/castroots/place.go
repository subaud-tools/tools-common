package castroots

import (
	"bytes"
	"fmt"
)

// WithPlace is the roots file data with the workspace name's place (where
// its specs and plans are published) set to place (owner/repo), and
// whether that changed anything. The first plans(<name>): line is
// rewritten in place, or one is added after the last line of the
// workspace's folders; every other line is kept byte for byte. Refused: a
// name that is not a plain name, a place that is not owner/repo, and a
// name no workspace line in data names.
func WithPlace(data []byte, name, place string) ([]byte, bool, error) {
	if !plainName(name) {
		return nil, false, fmt.Errorf("%q is not a workspace name: use letters, digits, '.', '-' and '_'", name)
	}
	if !plainPlace(place) {
		return nil, false, fmt.Errorf("%q is not a place: write it owner/repo", place)
	}
	line := []byte("plans(" + name + "):" + place)
	lines := bytes.SplitAfter(data, []byte("\n"))
	last := -1
	for i, raw := range lines {
		l, ok := ParseLine(string(raw))
		if !ok {
			continue
		}
		switch l.Kind {
		case KindPlans:
			if l.Name != name {
				continue
			}
			if l.Place == place {
				return data, false, nil
			}
			out := append([][]byte{}, lines...)
			out[i] = withEnding(line, raw)
			return bytes.Join(out, nil), true, nil
		case KindWorkspace:
			if lineName(l, Expand(l.Path)) == name {
				last = i
			}
		}
	}
	if last < 0 {
		return nil, false, fmt.Errorf("the roots file has no workspace %s", name)
	}
	out := make([][]byte, 0, len(lines)+1)
	out = append(out, lines[:last+1]...)
	if !bytes.HasSuffix(lines[last], []byte("\n")) {
		out[last] = append(append([]byte{}, lines[last]...), '\n')
	}
	out = append(out, append(line, '\n'))
	out = append(out, lines[last+1:]...)
	return bytes.Join(out, nil), true, nil
}

// withEnding is line with the line ending raw has (\r\n, \n or none).
func withEnding(line, raw []byte) []byte {
	out := append([]byte{}, line...)
	switch {
	case bytes.HasSuffix(raw, []byte("\r\n")):
		return append(out, '\r', '\n')
	case bytes.HasSuffix(raw, []byte("\n")):
		return append(out, '\n')
	}
	return out
}
