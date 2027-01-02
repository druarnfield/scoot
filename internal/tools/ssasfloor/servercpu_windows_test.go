package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The test's own process stands for the server's: what it uses is read, and
// grows with what it does.
func TestTheCPUOfAProgramIsReadByItsName(t *testing.T) {
	self := filepath.Base(os.Args[0])
	before, err := cpuUsed(self)
	if err != nil {
		t.Fatal(err)
	}
	for until := time.Now().Add(300 * time.Millisecond); time.Now().Before(until); {
	}
	after, err := cpuUsed(self)
	if err != nil {
		t.Fatal(err)
	}
	if used := after - before; used < 0.05 || used > 10 {
		t.Errorf("300 ms of work took %.3f s of CPU", used)
	}
	if s, err := cpuUsed("no-such-program.exe"); err == nil {
		t.Errorf("a program that does not run has used %v s", s)
	}
}
