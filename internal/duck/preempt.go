//go:build !windows

package duck

import (
	"fmt"
	"os"
	"strings"
	"syscall"
)

// Asynchronous preemption is turned off in every process that links this
// package: the scoot binary and the test binaries. See ADR 0009.
//
// Go preempts a goroutine that runs too long by sending its thread SIGURG. A
// thread that is inside a call into DuckDB can still receive one, and the
// mssql extension (v0.3.0) treated poll() interrupted by a signal (EINTR) as
// a failure or a timeout instead of waiting again, so a SQL Server read
// failed at random. The runtime reads GODEBUG only when the process starts,
// so the process starts again, in place, with asyncpreemptoff=1 added to
// GODEBUG.
//
// Scoot loads no extension now (Go drivers spec #209, change 7). The restart
// stays until a change of its own retires it and the decision with it: the
// suite still runs with asynchronous preemption off.
func init() {
	env, restart := withoutAsyncPreemption(os.Environ())
	if !restart {
		return
	}
	// Exec replaces the process: the pid, arguments, open files (stdin, stdout,
	// stderr), signal dispositions and exit code are those of the same
	// process. It returns only when it failed.
	err := syscall.Exec(self(), os.Args, env)
	fmt.Fprintf(os.Stderr, "scoot: could not restart with asynchronous preemption off (%v); "+
		"reads from SQL Server may fail at random\n", err)
}

// self is the path to exec this program again: /proc/self/exe on Linux, which
// still names this program if its file has been replaced since it started.
func self() string {
	const proc = "/proc/self/exe"
	if _, err := os.Stat(proc); err == nil {
		return proc
	}
	if exe, err := os.Executable(); err == nil {
		return exe
	}
	return os.Args[0]
}

// withoutAsyncPreemption returns the environment with asyncpreemptoff=1 added
// to GODEBUG, and whether the process must start again to have it. A GODEBUG
// that already sets asyncpreemptoff, to any value, is left as it is: that is
// how the process that started again knows not to, and how a person who
// wants async preemption back (asyncpreemptoff=0) keeps it.
func withoutAsyncPreemption(environ []string) ([]string, bool) {
	const name, setting = "GODEBUG=", "asyncpreemptoff=1"
	out := make([]string, 0, len(environ)+1)
	found := false
	for _, kv := range environ {
		value, ok := strings.CutPrefix(kv, name)
		if !ok {
			out = append(out, kv)
			continue
		}
		if found {
			continue // a duplicate: Go reads the first one, as os.Getenv does
		}
		found = true
		for _, part := range strings.Split(value, ",") {
			if key, _, _ := strings.Cut(part, "="); strings.TrimSpace(key) == "asyncpreemptoff" {
				return environ, false
			}
		}
		if value == "" {
			out = append(out, name+setting)
		} else {
			out = append(out, name+value+","+setting)
		}
	}
	if !found {
		out = append(out, name+setting)
	}
	return out, true
}
