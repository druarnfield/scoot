package main

import (
	"bytes"
	"io"
	"net"
	"testing"
	"time"
)

// through sends a question through a relay of this rate and gives the answer
// that came back, and how long it was in coming.
func through(t *testing.T, mbit float64, question, answer []byte) (asked, got []byte, took time.Duration, carried int64) {
	t.Helper()
	server, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	heard := make(chan []byte, 1)
	go func() {
		conn, err := server.Accept()
		if err != nil {
			heard <- nil
			return
		}
		defer conn.Close()
		b := make([]byte, len(question))
		_, _ = io.ReadFull(conn, b)
		heard <- b
		_, _ = conn.Write(answer)
	}()
	r, err := startRelay(server.Addr().String(), mbit)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", r.port()))
	if err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	if _, err := conn.Write(question); err != nil {
		t.Fatal(err)
	}
	got, err = io.ReadAll(conn)
	if err != nil {
		t.Fatal(err)
	}
	took = time.Since(began)
	conn.Close()
	return <-heard, got, took, r.stop()
}

// 2.5 MB at 80 Mbit/s is a quarter of a second, less the tenth of a second
// that the relay lets by after a pause.
func TestTheRelayHoldsWhatItForwardsToTheRate(t *testing.T) {
	question, answer := []byte("SELECT the grid"), bytes.Repeat([]byte("0123456789"), 250_000)
	asked, got, took, carried := through(t, 80, question, answer)
	if !bytes.Equal(asked, question) || !bytes.Equal(got, answer) {
		t.Errorf("the relay changed what it carried: %d bytes of %d, and back %d of %d", len(asked), len(question), len(got), len(answer))
	}
	if took < 140*time.Millisecond {
		t.Errorf("2.5 MB at 80 Mbit/s took %v", took)
	}
	if carried != int64(len(answer)) {
		t.Errorf("the relay says it carried %d bytes, not %d", carried, len(answer))
	}
}
