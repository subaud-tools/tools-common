package pageserve

// What casebook's shell did that pageserve now does too (DCSN6): the loop
// never starts serve, a hook when the serve the loop reaches is new, the
// error code on StatusError, a quiet loop while no serve runs, the presence
// body as a hook, and in Run a stream override and an entry hook.

import (
	"time"
)

// waitFor polls cond every 10ms for up to d.
func waitFor(d time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return cond()
}
