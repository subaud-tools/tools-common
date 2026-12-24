package tools

import "io"

// StubRuns swaps the Run of every registered command but help for one that
// only calls ran, so a test can dispatch logout or update and nothing happens.
// It returns the commands' names.
func (a *App) StubRuns(ran func(name string)) []string {
	var names []string
	for name, c := range a.registry {
		names = append(names, name)
		if c.Run == nil || name == "help" {
			continue
		}
		c.Run = func([]string, io.Writer, io.Writer) error { ran(name); return nil }
		a.registry[name] = c
	}
	return names
}
