package main

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

// queryLimitedInformation is PROCESS_QUERY_LIMITED_INFORMATION: enough for a
// process's times, and given for a service's process where more is not.
const queryLimitedInformation = 0x1000

// cpuUsed is the CPU time, in seconds, that the processes of a program have
// used since they began. No such process is an error, and not a zero.
func cpuUsed(program string) (float64, error) {
	return timeUsed(program, func(kernel, user float64) float64 { return kernel + user })
}

// kernelUsed is the part of cpuUsed that was in the kernel.
func kernelUsed(program string) (float64, error) {
	return timeUsed(program, func(kernel, _ float64) float64 { return kernel })
}

// timeUsed is what the processes of a program have used since they began:
// of takes each one's kernel and user time, in seconds.
func timeUsed(program string, of func(kernel, user float64) float64) (float64, error) {
	snapshot, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, fmt.Errorf("the list of processes: %w", err)
	}
	defer syscall.CloseHandle(snapshot)
	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	seconds, found := 0.0, false
	for err = syscall.Process32First(snapshot, &entry); err == nil; err = syscall.Process32Next(snapshot, &entry) {
		if !strings.EqualFold(syscall.UTF16ToString(entry.ExeFile[:]), program) {
			continue
		}
		kernel, user, err := processCPU(entry.ProcessID)
		if err != nil {
			return 0, fmt.Errorf("the CPU time of %s: %w", program, err)
		}
		seconds, found = seconds+of(kernel, user), true
	}
	if !found {
		return 0, fmt.Errorf("no process is %s", program)
	}
	return seconds, nil
}

// processCPU is one process's kernel time and its user time, in seconds.
func processCPU(id uint32) (kernel, user float64, err error) {
	process, err := syscall.OpenProcess(queryLimitedInformation, false, id)
	if err != nil {
		return 0, 0, err
	}
	defer syscall.CloseHandle(process)
	var created, ended, inKernel, inUser syscall.Filetime
	if err := syscall.GetProcessTimes(process, &created, &ended, &inKernel, &inUser); err != nil {
		return 0, 0, err
	}
	// In units of 100 ns, and not a time since 1601 as Filetime's own
	// Nanoseconds takes it.
	units := func(t syscall.Filetime) uint64 { return uint64(t.HighDateTime)<<32 | uint64(t.LowDateTime) }
	return float64(units(inKernel)) / 1e7, float64(units(inUser)) / 1e7, nil
}
