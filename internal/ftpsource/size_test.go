package ftpsource_test

// The size a server gives a file just before it sends it (issue #456). What is
// in the buffers between the two when a connection is lost has been sent as
// far as the server knows, so it can call a cut transfer whole: only the size
// it gave tells.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/ftpsource/ftptest"
)

// sized is a file of 24 bytes.
var sized = ftptest.File{Name: "orders.csv", Content: []byte("order_no\nA-0001\nA-0002\n\n")}

func TestFewerBytesThanTheServersOwnSizeAreALostConnectionWhateverItSaysOfThem(t *testing.T) {
	fake := &ftptest.Fake{Cut: func(string) (int, string, bool) { return 9, "226 Transfer complete.", true }}
	var got bytes.Buffer
	err := connect(t, fake.Serve(t, sized).Config(".")).Fetch(context.Background(), "orders.csv", &got)
	if got.Len() != 9 {
		t.Fatalf("%d bytes arrived, want the 9 before the cut", got.Len())
	}
	const says = "orders.csv could not be fetched: 9 of the 24 bytes that the server gave as its size arrived, though the server called the transfer whole: " +
		"it was cut short on the way, or the file shrank meanwhile"
	if !errors.Is(err, filesource.ErrLost) || errors.Is(err, io.EOF) || !strings.Contains(err.Error(), says) {
		t.Errorf("got %v, want a lost connection that says %q", err, says)
	}
}

// Servers without SIZE do not agree on how they say so, and some refuse it of
// one file. Each is fetched from as it was before scoot asked: a cut the
// server calls whole is then for the count against the listing to find.
func TestAServerThatGivesNoSizeIsFetchedFromAllTheSame(t *testing.T) {
	for _, reply := range []string{
		"500 Unknown command.", "502 Command not implemented.", "504 Not for that type.", "550 SIZE not allowed.",
		"530 Not for this login.", "450 The file is busy.", "213 about 24", "213-24\r\n213 End",
	} {
		t.Run(reply, func(t *testing.T) {
			for what, arrives := range map[string]int{"whole": 24, "cut": 9} {
				fake := &ftptest.Fake{
					Answer: func(command, _ string) (string, bool) { return reply, command == "SIZE" },
					Cut:    func(string) (int, string, bool) { return arrives, "226 Transfer complete.", true },
				}
				var got bytes.Buffer
				err := connect(t, fake.Serve(t, sized).Config(".")).Fetch(context.Background(), "orders.csv", &got)
				if err != nil || !bytes.Equal(got.Bytes(), sized.Content[:arrives]) {
					t.Errorf("%s: got %q and %v, want the %d bytes that were sent and no error", what, got.String(), err, arrives)
				}
			}
		})
	}
}

// A size refused because the file is not there leaves the fetch to say so.
func TestAMissingFileIsNamedByItsFetchAndNotByItsSize(t *testing.T) {
	fake := &ftptest.Fake{}
	err := connect(t, fake.Serve(t, sized).Config(".")).Fetch(context.Background(), "gone.csv", io.Discard)
	if err == nil || errors.Is(err, filesource.ErrLost) || !strings.Contains(err.Error(), `gone.csv could not be opened: the server says "550 Failed to open file."`) {
		t.Errorf("got %v, want the refusal of the fetch", err)
	}
}

func TestAConnectionLostAtTheSizeIsALostConnection(t *testing.T) {
	for reply, says := range map[string]string{
		"421 Timeout.": "421 Timeout.",
		"":             "the connection to 127.0.0.1 was lost", // it hangs up
	} {
		t.Run(reply, func(t *testing.T) {
			fake := &ftptest.Fake{Answer: func(command, _ string) (string, bool) { return reply, command == "SIZE" }}
			err := connect(t, fake.Serve(t, sized).Config(".")).Fetch(context.Background(), "orders.csv", io.Discard)
			if !errors.Is(err, filesource.ErrLost) || errors.Is(err, io.EOF) || !strings.Contains(err.Error(), "orders.csv could not be opened") || !strings.Contains(err.Error(), says) {
				t.Errorf("got %v, want a lost connection that names the file and says %q", err, says)
			}
			if slices.Contains(fake.Commands(), "RETR") {
				t.Error("the file was asked for on the lost connection")
			}
		})
	}
}

// Only fewer bytes are a cut. More are a file that grew, which the count
// against the listing finds.
func TestMoreBytesThanTheServersSizeAreNoLostConnection(t *testing.T) {
	fake := &ftptest.Fake{Answer: func(command, _ string) (string, bool) { return "213 5", command == "SIZE" }}
	if err := connect(t, fake.Serve(t, sized).Config(".")).Fetch(context.Background(), "orders.csv", io.Discard); err != nil {
		t.Errorf("got %v, want no error", err)
	}
}
