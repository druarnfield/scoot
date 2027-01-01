//go:build !windows

package main

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

// procStat is what the OS has counted for this process so far. On Linux the
// peak working set is the peak resident set, and there is no peak commit.
type procStat struct {
	CPUUser    float64 `json:"cpu_user_s"`
	CPUKernel  float64 `json:"cpu_kernel_s"`
	PeakWS     uint64  `json:"peak_working_set"`
	PeakCommit uint64  `json:"peak_commit"`
	IORead     uint64  `json:"io_read_bytes"`
	IOWrite    uint64  `json:"io_write_bytes"`
	IOOther    uint64  `json:"io_other_bytes"`
}

func readProcStat() procStat {
	var s procStat
	var u syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &u) == nil {
		s.CPUUser = float64(u.Utime.Sec) + float64(u.Utime.Usec)/1e6
		s.CPUKernel = float64(u.Stime.Sec) + float64(u.Stime.Usec)/1e6
		s.PeakWS = uint64(u.Maxrss) << 10
	}
	if b, err := os.ReadFile("/proc/self/io"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			name, value, _ := strings.Cut(line, ": ")
			n, _ := strconv.ParseUint(value, 10, 64)
			switch name {
			case "read_bytes":
				s.IORead = n
			case "write_bytes":
				s.IOWrite = n
			}
		}
	}
	return s
}
