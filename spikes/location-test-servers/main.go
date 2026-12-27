// Command spike tries, against throwaway containers that run.sh starts, the
// three cases ADR 0028 left untried (ticket #386): SFTP with a private key
// given as text in an environment variable and a checked host key, FTPS
// explicit and implicit against a server that demands TLS session reuse, and
// aws-sdk-go-v2 against S3-compatible stores with a custom endpoint and
// path-style addressing. It is research code: it prints what happened and
// is not part of scoot.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: spike sftp|ftp|s3 ...")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "sftp":
		err = runSFTP(os.Args[2:])
	case "ftp":
		err = runFTP(os.Args[2:])
	case "s3":
		err = runS3(os.Args[2:])
	default:
		err = fmt.Errorf("unknown case %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "spike:", err)
		os.Exit(1)
	}
}

// result prints one line per trial, so the output reads as a table.
func result(name string, err error, detail string) {
	if err != nil {
		fmt.Printf("%-58s FAIL  %v\n", name, oneLine(err.Error()))
		return
	}
	fmt.Printf("%-58s ok    %s\n", name, detail)
}

// expectFail prints a trial that is meant to fail: it is "ok" when it does.
func expectFail(name string, err error) {
	if err == nil {
		fmt.Printf("%-58s UNEXPECTED SUCCESS\n", name)
		return
	}
	fmt.Printf("%-58s refused as expected: %v\n", name, oneLine(err.Error()))
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " | ")
	if len(s) > 400 {
		s = s[:400] + "..."
	}
	return s
}

// sinceStart reports how long after the container was started (run.sh puts
// the time in SPIKE_STARTED, in Unix nanoseconds) the first login worked.
func sinceStart() string {
	v := os.Getenv("SPIKE_STARTED")
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return "unknown"
	}
	return time.Since(time.Unix(0, n)).Round(10 * time.Millisecond).String()
}

// retry calls f until it succeeds or the time is up.
func retry(limit time.Duration, f func() error) error {
	deadline := time.Now().Add(limit)
	for {
		err := f()
		if err == nil || time.Now().After(deadline) {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func sha(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:8])
}

// stallTrial shows what a fetch does when the server stops sending mid-file:
// once the first bytes have arrived it freezes the container with `docker
// pause`, and stands in for ADR 0020's "a minute with no bytes" with a
// shorter watchdog that closes the connection under the library. It reports
// how the copy ended and how many bytes it had when it did, then unpauses.
// copyTo is the fetch: it writes the file's bytes to w.
func stallTrial(name, container string, size int64, copyTo func(w io.Writer) error, closeConn func() error, idle time.Duration) {
	w := &watched{}
	w.last.Store(time.Now().UnixNano())
	paused := make(chan struct{})
	w.onFirst = func() {
		if out, err := exec.Command("docker", "pause", container).CombinedOutput(); err != nil {
			fmt.Printf("docker pause: %v: %s\n", err, out)
		}
		w.last.Store(time.Now().UnixNano())
		close(paused)
	}
	defer exec.Command("docker", "unpause", container).Run()
	var fired atomic.Int64
	done := make(chan struct{})
	go func() {
		select {
		case <-paused:
		case <-done:
			return
		}
		t := time.NewTicker(50 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if time.Since(time.Unix(0, w.last.Load())) > idle {
					fired.Store(time.Now().UnixNano())
					closeConn()
					return
				}
			}
		}
	}()
	err := copyTo(w)
	close(done)
	got := w.total.Load()
	if fired.Load() == 0 {
		result(name, fmt.Errorf("the copy ended by itself with %d of %d bytes: %v", got, size, err), "")
		return
	}
	after := time.Since(time.Unix(0, fired.Load())).Round(time.Millisecond)
	if err == nil {
		result(name, fmt.Errorf("the copy returned no error %s after the watchdog closed the connection, with %d of %d bytes: a short file looks complete unless the size is checked", after, got, size), "")
		return
	}
	result(name, nil, fmt.Sprintf("returned %s after the watchdog closed the connection, %d of %d bytes, with: %v", after, got, size, oneLine(err.Error())))
}

// watched counts bytes, keeps the time of the last write, and calls onFirst
// once, after the first write.
type watched struct {
	total   atomic.Int64
	last    atomic.Int64
	once    sync.Once
	onFirst func()
}

func (w *watched) Write(p []byte) (int, error) {
	w.total.Add(int64(len(p)))
	w.last.Store(time.Now().UnixNano())
	w.once.Do(w.onFirst)
	return len(p), nil
}

// readLoop copies by Read calls alone, hiding any WriteTo the reader has.
func readLoop(r io.Reader) func(io.Writer) error {
	return func(w io.Writer) error {
		_, err := io.CopyBuffer(w, struct{ io.Reader }{r}, make([]byte, 32*1024))
		return err
	}
}

func envInt(name string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil {
		return n
	}
	return def
}
