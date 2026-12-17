package script

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// limitWorkerMemory caps this process's address space at its current size plus headroom.
// The Go runtime reserves about a gigabyte of address space at start, so a fixed limit
// would either stop it starting or allow far too much; growth is what matters.
func limitWorkerMemory(headroom uint64) {
	size, ok := addressSpace()
	if !ok {
		return
	}
	limit := size + headroom
	_ = syscall.Setrlimit(syscall.RLIMIT_AS, &syscall.Rlimit{Cur: limit, Max: limit})
}

// addressSpace reads VmSize, in bytes, from /proc/self/status.
func addressSpace() (uint64, bool) {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return 0, false
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "VmSize:") {
			continue
		}
		fields := strings.Fields(strings.TrimPrefix(line, "VmSize:"))
		if len(fields) != 2 || fields[1] != "kB" {
			return 0, false
		}
		kb, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			return 0, false
		}
		return kb * 1024, true
	}
	return 0, false
}
