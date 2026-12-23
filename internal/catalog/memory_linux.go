package catalog

import (
	"math"
	"os"
	"path"
	"strconv"
	"strings"
	"syscall"
)

// memory is how much there is for this server: what the computer has, or less where its
// container or service is held to less.
func memory() int64 {
	total := int64(math.MaxInt64)
	var s syscall.Sysinfo_t
	if syscall.Sysinfo(&s) == nil {
		total = int64(s.Totalram) * int64(max(s.Unit, 1))
	}
	own, _ := os.ReadFile("/proc/self/cgroup") // without it, as without a limit, the computer's counts
	for line := range strings.Lines(string(own)) {
		if at, ok := strings.CutPrefix(strings.TrimSpace(line), "0::"); ok {
			b, _ := os.ReadFile(path.Join("/sys/fs/cgroup", at, "memory.max"))
			if n, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64); err == nil && n > 0 { // else "max"
				total = min(total, n)
			}
		}
	}
	return total
}
