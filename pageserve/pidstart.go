package pageserve

import (
	"os"

	tools "github.com/subaud-tools/tools-common"
)

// A PID ALONE DOESN'T NAME A PROCESS: after a restart the kernel gives a dead
// serve's pid to another program, and its record would read as live. So a
// record carries its writer's start as well (pid_start), compared for
// equality and never as a time. The file's modification time can't stand in
// for it: on Linux a process's start on the wall clock moves when the clock
// is set, which would make a live serve look younger than its own record.

// ownStart is the pid_start to write in a record naming pid: this process's
// own when pid is it, else was, the record's as read. A process never
// vouches for another's pid, which may already be reused.
func ownStart(pid int, was string) string {
	if pid == os.Getpid() {
		return processStart(pid)
	}
	return was
}

// writerAlive reports whether the process that wrote a record still runs:
// pid runs, and it started when the record says. A record with no start (an
// older build's) and a start that can't be read are judged by the pid alone,
// so a live process is never taken for a dead one.
func writerAlive(pid int, start string) bool {
	if !tools.PIDAlive(pid) {
		return false
	}
	if start == "" {
		return true
	}
	now := processStart(pid)
	return now == "" || now == start
}
