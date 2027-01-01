package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// procStat is what Windows has counted for this process so far.
type procStat struct {
	CPUUser    float64 `json:"cpu_user_s"`
	CPUKernel  float64 `json:"cpu_kernel_s"`
	PeakWS     uint64  `json:"peak_working_set"`
	PeakCommit uint64  `json:"peak_commit"`
	IORead     uint64  `json:"io_read_bytes"`
	IOWrite    uint64  `json:"io_write_bytes"`
	IOOther    uint64  `json:"io_other_bytes"`
}

type memCounters struct {
	cb                         uint32
	pageFaultCount             uint32
	peakWorkingSetSize         uintptr
	workingSetSize             uintptr
	quotaPeakPagedPoolUsage    uintptr
	quotaPagedPoolUsage        uintptr
	quotaPeakNonPagedPoolUsage uintptr
	quotaNonPagedPoolUsage     uintptr
	pagefileUsage              uintptr
	peakPagefileUsage          uintptr
}

type ioCounters struct {
	readOps, writeOps, otherOps       uint64
	readBytes, writeBytes, otherBytes uint64
}

var (
	kernel32        = windows.NewLazySystemDLL("kernel32.dll")
	procMemInfo     = kernel32.NewProc("K32GetProcessMemoryInfo")
	procIoCounters  = kernel32.NewProc("GetProcessIoCounters")
	hundredNanosecs = 1e-7
)

func readProcStat() procStat {
	var s procStat
	h := windows.CurrentProcess()
	var creation, exit, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &creation, &exit, &kernel, &user) == nil {
		s.CPUKernel = float64(uint64(kernel.HighDateTime)<<32|uint64(kernel.LowDateTime)) * hundredNanosecs
		s.CPUUser = float64(uint64(user.HighDateTime)<<32|uint64(user.LowDateTime)) * hundredNanosecs
	}
	var m memCounters
	m.cb = uint32(unsafe.Sizeof(m))
	if r, _, _ := procMemInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.cb)); r != 0 {
		s.PeakWS, s.PeakCommit = uint64(m.peakWorkingSetSize), uint64(m.peakPagefileUsage)
	}
	var io ioCounters
	if r, _, _ := procIoCounters.Call(uintptr(h), uintptr(unsafe.Pointer(&io))); r != 0 {
		s.IORead, s.IOWrite, s.IOOther = io.readBytes, io.writeBytes, io.otherBytes
	}
	return s
}
