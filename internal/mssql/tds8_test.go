package mssql_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	mssqldb "github.com/microsoft/go-mssqldb"
	"github.com/microsoft/go-mssqldb/msdsn"
)

// These tests hold what the driver scoot carries sends on a TDS 8 session
// (`encrypt: strict`), against a server of their own that only records it:
// no SQL Server on Linux takes TDS 8. A server reports TDS 8 as 0x08000000,
// a number below every TDS 7 version's, and a TDS 8 session is still to be
// sent what TDS 7.4 is (third_party/go-mssqldb.patches/0003).

// The message types of [MS-TDS] 2.2.3.1.1 that the tests read.
const (
	tdsRPC      = 3
	tdsReply    = 4
	tdsBulkLoad = 7
)

// tds8Message is one message a client sent: its type and its data.
type tds8Message struct {
	kind byte
	data []byte
}

// tds8Server is a server that takes one TDS 8 session: TLS first, with the
// ALPN name `tds/8.0`, then a login it acknowledges as TDS 8. It answers
// every message after with a result of one int column, id, and no rows, and
// hands the message over. It returns the settings that connect to it.
func tds8Server(t *testing.T) (msdsn.Config, <-chan tds8Message) {
	t.Helper()
	// The certificate is httptest's, which is for 127.0.0.1.
	borrowed := httptest.NewUnstartedServer(nil)
	borrowed.StartTLS()
	certificate := borrowed.TLS.Certificates
	roots := borrowed.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
	borrowed.Close()
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: certificate, NextProtos: []string{"tds/8.0"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })

	sent := make(chan tds8Message, 16)
	go func() {
		defer close(sent)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		// PRELOGIN: the version, at offset 11 and 6 bytes long, and
		// ENCRYPTION, at 17 and 1 byte long: 2, not supported, since TLS is
		// already under the session.
		prelogin := []byte{0, 0, 11, 0, 6, 1, 0, 17, 0, 1, 0xff, 16, 0, 0, 0, 0, 0, 2}
		// LOGINACK, 10 bytes: the T-SQL interface, TDS 8, no program name
		// and a version of zeros. Then DONE.
		done := []byte{0xfd, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
		loginAck := append([]byte{0xad, 10, 0, 1, 0x08, 0, 0, 0, 0, 0, 0, 0, 0}, done...)
		// COLMETADATA of one column: user type 0, no flags, int, `id`.
		result := append([]byte{0x81, 1, 0, 0, 0, 0, 0, 0, 0, 0x38, 2, 'i', 0, 'd', 0}, done...)
		for _, reply := range [][]byte{prelogin, loginAck} {
			if _, err := readTDS(conn); err != nil {
				return
			}
			if err := writeTDS(conn, reply); err != nil {
				return
			}
		}
		for {
			message, err := readTDS(conn)
			if err != nil {
				return
			}
			sent <- message
			// The DONE comes in a packet of its own and a moment later, as the
			// network may bring it: who does not wait for it is found out.
			if err := writeTDSPacket(conn, result[:len(result)-len(done)], false); err != nil {
				return
			}
			time.Sleep(20 * time.Millisecond)
			if err := writeTDS(conn, done); err != nil {
				return
			}
		}
	}()

	address := listener.Addr().(*net.TCPAddr)
	return msdsn.Config{
		Host: "127.0.0.1", Port: uint64(address.Port), User: "sa", Password: "unused",
		Encryption: msdsn.EncryptionStrict, TLSConfig: &tls.Config{RootCAs: roots, ServerName: "127.0.0.1"}, Protocols: []string{"tcp"}, DialTimeout: 5 * time.Second,
		Encoding: msdsn.EncodeParameters{Timezone: time.UTC},
	}, sent
}

// readTDS reads one message: packets of an 8-byte header, whose second byte
// says with its lowest bit that the message ends, and whose third and fourth
// are the packet's length.
func readTDS(r io.Reader) (tds8Message, error) {
	var message tds8Message
	for {
		header := make([]byte, 8)
		if _, err := io.ReadFull(r, header); err != nil {
			return message, err
		}
		data := make([]byte, int(binary.BigEndian.Uint16(header[2:]))-len(header))
		if _, err := io.ReadFull(r, data); err != nil {
			return message, err
		}
		message.kind, message.data = header[0], append(message.data, data...)
		if header[1]&1 != 0 {
			return message, nil
		}
	}
}

// writeTDS sends a reply in one packet.
func writeTDS(w io.Writer, data []byte) error { return writeTDSPacket(w, data, true) }

// writeTDSPacket sends one packet of a reply, its last or not.
func writeTDSPacket(w io.Writer, data []byte, last bool) error {
	header := []byte{tdsReply, 0, 0, 0, 0, 0, 1, 0}
	if last {
		header[1] = 1
	}
	binary.BigEndian.PutUint16(header[2:], uint16(len(header)+len(data)))
	_, err := w.Write(append(header, data...))
	return err
}

// next is the next message of a kind the client sent.
func next(t *testing.T, sent <-chan tds8Message, kind byte) []byte {
	t.Helper()
	for {
		select {
		case message, open := <-sent:
			if !open {
				t.Fatalf("the session ended before a message of type %d", kind)
			}
			if message.kind == kind {
				return message.data
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("no message of type %d in 10 seconds", kind)
		}
	}
}

// A bulk copy first asks for its table's columns, and reads that reply to its
// end. The driver used to close it early, which cancels the statement, and to
// fail the copy when the server's word on the cancel did not come in time:
// a load then said that the connection was lost (#312, #314). This server
// confirms no cancel, so a copy that sends one fails here.
func TestABulkCopyCancelsNothingToLearnItsColumns(t *testing.T) {
	t.Parallel()
	settings, sent := tds8Server(t)
	db := sql.OpenDB(mssqldb.NewConnectorConfig(settings))
	defer db.Close()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := bulk(conn, "t", []string{"id"}, mssqldb.BulkOptions{}, nil, []byte{0xd1, 42, 0, 0, 0}); err != nil {
		t.Error(err)
	}
	conn.Close()
	db.Close()
	const attention = 6
	copies := 0
	for message := range sent {
		switch message.kind {
		case attention:
			t.Error("the copy cancelled a statement")
		case tdsBulkLoad:
			copies++
		}
	}
	if copies != 1 && !t.Failed() {
		t.Errorf("the server was sent %d bulk copies, want 1", copies)
	}
}

// A load under TDS 8. The column's user type is four bytes and the closing
// DONE counts its rows in eight, as from TDS 7.2 on ([MS-TDS] 2.2.7.4 and
// 2.2.7.6): SQL Server refuses the two bytes of before with error 4816.
func TestABulkCopyUnderTDS8IsFramedAsUnderTDS74(t *testing.T) {
	t.Parallel()
	settings, sent := tds8Server(t)
	db := sql.OpenDB(mssqldb.NewConnectorConfig(settings))
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	row := []byte{0xd1, 42, 0, 0, 0}
	if _, _, err := bulk(conn, "t", []string{"id"}, mssqldb.BulkOptions{}, nil, row); err != nil {
		t.Fatal(err)
	}
	want := bytes.Join([][]byte{
		{0x81, 1, 0}, // COLMETADATA, one column
		{0, 0, 0, 0}, // its user type
		{0, 0},       // its flags
		{0x38},       // int
		{2, 'i', 0, 'd', 0},
		row,
		{0xfd, 0, 0, 0, 0}, // DONE: the last, of no command
		{0, 0, 0, 0, 0, 0, 0, 0},
	}, nil)
	if got := next(t, sent, tdsBulkLoad); !bytes.Equal(got, want) {
		t.Errorf("the bulk load sent\n% x, want\n% x", got, want)
	}
}

// A time given as a parameter under TDS 8 goes as datetimeoffset(7), as from
// TDS 7.3 on, and not as the datetime of before, which keeps three digits.
func TestATimeParameterUnderTDS8IsADatetimeoffset(t *testing.T) {
	t.Parallel()
	settings, sent := tds8Server(t)
	db := sql.OpenDB(mssqldb.NewConnectorConfig(settings))
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, "SELECT @p1", time.Date(2025, 1, 2, 12, 0, 0, 120456700, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	rows.Close()

	// The parameter: its name, no flags, datetimeoffset (0x2b) of scale 7,
	// ten bytes long: the time in 100 ns, the day and the offset.
	want := append([]byte{3}, utf16le("@p1")...)
	want = append(want, 0, 0x2b, 7, 10, 0x57, 0x41, 0x47, 0x95, 0x64, 0xb4, 0x47, 0x0b, 0, 0)
	if got := next(t, sent, tdsRPC); !bytes.Contains(got, want) {
		t.Errorf("the call sent\n% x, which does not hold the parameter\n% x", got, want)
	}
}
