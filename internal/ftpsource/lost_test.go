package ftpsource_test

// What a new connection may cure, by the server's reply (RFC 959, section
// 4.2): a transfer has two connections, and one can be lost while the other
// goes on.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/ftpsource"
	"github.com/druarnfield/scoot/internal/ftpsource/ftptest"
)

// huge is the size of a file the server cannot have sent before the relay cuts
// it. What the buffers between the two hold counts as sent: of 8 MiB they may
// hold all that is left, and the server then says 226 of a transfer that was
// cut. A run finds that by the count of the bytes (internal/extract).
const huge = 1 << 30

func TestADataConnectionCutAloneIsALostConnectionAndTheSessionGoesOn(t *testing.T) {
	eachEncrypt(t, func(t *testing.T, server ftptest.Server) {
		orders := ftptest.File{Name: "orders.csv", Content: []byte("order_no\nA-0001\n")}
		root := ftptest.Root(t, orders, ftptest.File{Name: "large.bin"})
		// It has no bytes on the disk: the file system gives zeros for them.
		if err := os.Truncate(ftptest.Local(t, root, "large.bin"), huge); err != nil {
			t.Fatal(err)
		}
		r := newRelay(t, server)
		driver := connect(t, server.Config(root))
		// Only the data connection of the large file brings so much.
		r.CutAfter(200 << 10)
		var got bytes.Buffer
		err := driver.Fetch(context.Background(), "large.bin", &got)
		if _, cuts := r.Counts(); cuts != 1 || got.Len() > 200<<10 {
			t.Fatalf("the relay cut %d connections and %d bytes arrived, want one cut part way", cuts, got.Len())
		}
		if !errors.Is(err, filesource.ErrLost) || errors.Is(err, io.EOF) || !strings.Contains(err.Error(), "large.bin could not be fetched") {
			t.Errorf("got %v, want a lost connection that names the file", err)
		}
		// Over plain FTP nothing but the server's reply tells of the cut. Under
		// TLS the data connection shows it too, unless it came between two
		// records, which Go takes for the end.
		if server.Encrypt == ftpsource.Disable && (err == nil || !strings.Contains(err.Error(), `the server says "426 `)) {
			t.Errorf("got %v, want the server's 426", err)
		}
		files, err := driver.List(context.Background(), "", false)
		if err != nil || len(files) != 2 {
			t.Errorf("a listing on the control connection that was not cut gave %v and %v, want the two files", files, err)
		}
		got.Reset()
		if err := driver.Fetch(context.Background(), "orders.csv", &got); err != nil || !bytes.Equal(got.Bytes(), orders.Content) {
			t.Errorf("a fetch after it gave %q and %v, want the whole of orders.csv", got.String(), err)
		}
	})
}

// 421, 425 and 426 are of the connections. A first digit of 4, which RFC 959
// has for what may pass, does not tell them: 450 is a file that is busy and
// 451 a disk that could not be read. Nor does a second digit of 2: 522 is
// vsftpd's for a data connection whose TLS it does not take, and it would not
// take the next.
func TestAReplyInPlaceOfATransferIsLostOnlyWhenItIsOfTheConnections(t *testing.T) {
	file := ftptest.File{Name: "orders.csv", Content: []byte("order_no\nA-0001\n")}
	for reply, lost := range map[string]bool{
		"421 Timeout.":                          true,
		"425 Failed to establish connection.":   true,
		"426 Connection closed.":                true,
		"450 The file is busy.":                 false,
		"451 Local error in processing.":        false,
		"550 Failed to open file.":              false,
		"530 Please login with USER and PASS.":  false,
		"551 Requested action aborted.":         false,
		"552 Exceeded the storage allocation.":  false,
		"500 Unknown command.":                  false,
		"501 The name of the file is not one.":  false,
		"522 SSL connection failed; no resume.": false,
	} {
		t.Run(reply[:3], func(t *testing.T) {
			for command, call := range map[string]func(*ftpsource.Driver) error{
				"RETR": func(d *ftpsource.Driver) error {
					return d.Fetch(context.Background(), "orders.csv", io.Discard)
				},
				"LIST": func(d *ftpsource.Driver) error {
					_, err := d.List(context.Background(), "", false)
					return err
				},
			} {
				fake := &ftptest.Fake{Answer: func(asked, _ string) (string, bool) { return reply, asked == command }}
				err := call(connect(t, fake.Serve(t, file).Config(".")))
				if err == nil || errors.Is(err, filesource.ErrLost) != lost || !strings.Contains(err.Error(), reply) {
					t.Errorf("%s answered with %q gave %v, want an error with the reply in it that is a lost connection: %v", command, reply, err, lost)
				}
			}
		})
	}
}
