//go:build linux

package pageserve

import (
	"bytes"
	"fmt"
	"os"
	"strings"
)

// processStart is the boot pid started in and its start in clock ticks since
// that boot (/proc/<pid>/stat field 22), neither of which moves when the
// clock is set; "" when it can't be read, such as another user's process
// under hidepid.
func processStart(pid int) string {
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return ""
	}
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return ""
	}
	// Field 2, the command in parentheses, can hold spaces and parentheses:
	// count from its end, where field 3 begins.
	f := bytes.Fields(stat[bytes.LastIndexByte(stat, ')')+1:])
	if len(f) < 20 {
		return ""
	}
	return strings.TrimSpace(string(boot)) + "/" + string(f[19])
}
