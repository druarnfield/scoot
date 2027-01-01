//go:build !windows

package main

// procStat is what the OS has counted for this process; off Windows nothing
// is read, and the program is only compiled there.
type procStat struct {
	CPUUser    float64 `json:"cpu_user_s"`
	CPUKernel  float64 `json:"cpu_kernel_s"`
	PeakWS     uint64  `json:"peak_working_set"`
	PeakCommit uint64  `json:"peak_commit"`
	IORead     uint64  `json:"io_read_bytes"`
	IOWrite    uint64  `json:"io_write_bytes"`
	IOOther    uint64  `json:"io_other_bytes"`
}

func readProcStat() procStat { return procStat{} }
