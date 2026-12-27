package local_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/engine"
)

// What crosses the network during a measurement whose source is on another
// server: how many bytes, as this machine's kernel counts them, and when the
// last key of a sweep had arrived, as scoot tells its progress.

// traffic is the bytes a connection received and sent.
type traffic struct{ received, sent int64 }

// connections reads what `ss -tinpHO` says of a process's connections: the
// traffic of each by its end on this machine.
func connections(said string, pid int) map[string]traffic {
	of := map[string]traffic{}
	for _, line := range strings.Split(said, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.Contains(line, fmt.Sprintf("pid=%d,", pid)) {
			continue
		}
		var moved traffic
		for _, field := range fields[5:] {
			name, value, _ := strings.Cut(field, ":")
			n, _ := strconv.ParseInt(value, 10, 64)
			switch name {
			case "bytes_received":
				moved.received = n
			case "bytes_sent":
				moved.sent = n
			}
		}
		of[fields[3]] = moved
	}
	return of
}

// tally adds up traffic over looks at the connections that are open: one
// that is closed keeps what it was last seen with, and one that starts from
// less than it had is another on the same port.
type tally struct {
	last  map[string]traffic
	total traffic
}

func (c *tally) add(open map[string]traffic) {
	for name, now := range open {
		before := c.last[name]
		if now.received < before.received || now.sent < before.sent {
			before = traffic{}
		}
		c.total.received += now.received - before.received
		c.total.sent += now.sent - before.sent
	}
	c.last = open
}

// wire counts what this process and one server send each other, ten times a
// second until the test ends. What a connection moves between the last look
// and its end is not counted.
type wire struct {
	mu    sync.Mutex
	tally tally
}

func newWire(t *testing.T, host string, port int) *wire {
	t.Helper()
	if _, err := exec.LookPath("ss"); err != nil {
		t.Fatalf("the bytes are counted by ss, of iproute2: %v", err)
	}
	addresses, err := net.LookupHost(host)
	if err != nil {
		t.Fatal("the server's name has no address")
	}
	w := &wire{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ctx.Err() == nil {
			said, err := exec.CommandContext(ctx, "ss", "-tinpHO", "dst", net.JoinHostPort(addresses[0], strconv.Itoa(port))).Output()
			if err == nil {
				w.mu.Lock()
				w.tally.add(connections(string(said), os.Getpid()))
				w.mu.Unlock()
			}
			select {
			case <-ctx.Done():
			case <-time.After(100 * time.Millisecond):
			}
		}
	}()
	t.Cleanup(func() { cancel(); <-done })
	return w
}

// moved is all that was counted so far.
func (w *wire) moved() traffic {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.tally.total
}

// keysArrived takes a run's events and tells when all the keys of its sweep
// had arrived.
type keysArrived struct {
	rows int64
	// from is the wire they came over, and received what it had counted half a
	// second after they were there, before the sweep's next read of the
	// source: it looks only ten times a second.
	from     *wire
	received int64
	took     time.Duration
	told     bool
}

func (k *keysArrived) Event(ev engine.Event) {
	if ev.Event != engine.EventStageProgress || ev.Stage == nil || *ev.Stage != engine.StageExtract || ev.Rows == nil || *ev.Rows != k.rows {
		return
	}
	at := time.Duration(*ev.DurationMS) * time.Millisecond
	if !k.told {
		k.told, k.took = true, at
	}
	if k.from != nil && at <= k.took+500*time.Millisecond {
		k.received = k.from.moved().received
	}
}

func TestTheTrafficOfAProcessIsReadFromItsConnections(t *testing.T) {
	t.Parallel()
	const said = `ESTAB 0      0      10.0.0.5:34076 192.0.2.7:1433 users:(("local.test",pid=41,fd=22)) cubic wscale:7,7 rto:206 bytes_sent:3370 bytes_acked:3371 bytes_received:1877 segs_out:13
ESTAB 0      0      10.0.0.5:34077 192.0.2.7:1433 users:(("local.test",pid=410,fd=22)) cubic bytes_sent:9 bytes_acked:9 bytes_received:9
ESTAB 0      0      10.0.0.5:34078 192.0.2.7:1433 users:(("local.test",pid=41,fd=23)) cubic wscale:7,7 bytes_acked:1 segs_out:1
`
	got := connections(said, 41)
	if len(got) != 2 || got["10.0.0.5:34076"] != (traffic{received: 1877, sent: 3370}) || got["10.0.0.5:34078"] != (traffic{}) {
		t.Errorf("the process's connections are %+v", got)
	}
}

func TestTrafficIsAddedUpOverConnectionsThatComeAndGo(t *testing.T) {
	t.Parallel()
	var c tally
	for _, open := range []map[string]traffic{
		{"a": {100, 10}},
		{"a": {150, 10}, "b": {1000, 0}},
		{"b": {4000, 5}},
		{"b": {4000, 5}, "a": {30, 2}},
		// The port of b again, by another connection.
		{"b": {70, 1}},
	} {
		c.add(open)
	}
	if want := (traffic{received: 150 + 4000 + 30 + 70, sent: 10 + 5 + 2 + 1}); c.total != want {
		t.Errorf("the traffic is %+v, want %+v", c.total, want)
	}
}

func TestTheKeyReadEndsWithTheFirstWordOfEveryRow(t *testing.T) {
	t.Parallel()
	k := &keysArrived{rows: 1000}
	extract, load := engine.StageExtract, engine.StageLoad
	say := func(kind engine.EventKind, stage *engine.Stage, rows, ms int64) {
		k.Event(engine.Event{Event: kind, Stage: stage, Rows: &rows, DurationMS: &ms})
	}
	k.Event(engine.Event{Event: engine.EventLog})
	say(engine.EventStageProgress, &extract, 400, 50)
	say(engine.EventStageProgress, &load, 1000, 60)
	if k.told {
		t.Fatal("it was told before every key had arrived")
	}
	say(engine.EventStageProgress, &extract, 1000, 150)
	say(engine.EventStageProgress, &extract, 1000, 200)
	if !k.told || k.took != 150*time.Millisecond {
		t.Errorf("the key read took %s, want 150ms", k.took)
	}
}
