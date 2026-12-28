package s3source_test

// ADR 0018 has a failure recognised by its type or code. Two failures of
// this package have neither: the library's type is not exported, and scoot
// matches on its text. Each test here makes the library itself produce the
// failure, against a server in this process, and fails where scoot no
// longer recognises it: an upgrade that rewords the text is caught here.
// internal/error_text_test.go names these tests beside the two places.

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/s3source"
)

// fakeStore is the settings of a store that is a server in this process.
func fakeStore(endpoint string) s3source.Config {
	return s3source.Config{
		Bucket: "drop", Region: "us-east-1", Endpoint: endpoint, PathStyle: true,
		AccessKeyID: "made-up-key", SecretAccessKey: "made-up-secret", TrustServerCertificate: true,
	}
}

// The SDK's checksum failure is a type of a package of its own: "checksum
// did not match" is all that says the bytes that arrived are not the ones
// the store holds a checksum of, and that another attempt may cure it.
func TestTheSDKsChecksumFailureIsRecognisedByItsText(t *testing.T) {
	store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The CRC32 of other bytes than the ones sent.
		w.Header().Set("x-amz-checksum-crc32", "AAAAAA==")
		w.Header().Set("ETag", `"0123456789abcdef0123456789abcdef"`)
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write([]byte("the bytes that arrive"))
	}))
	defer store.Close()
	var got bytes.Buffer
	err := connect(t, fakeStore(store.URL)).Fetch(context.Background(), "orders.bin", &got)
	if err == nil {
		t.Fatal("the fetch passed: the SDK no longer checks what arrives against the store's checksum")
	}
	if !errors.Is(err, filesource.ErrLost) || !strings.Contains(err.Error(), "the bytes that arrived are not the ones the store holds a checksum of") {
		t.Errorf("got %v\nwant a lost connection that says the bytes are not the ones the store holds a checksum of: "+
			"the SDK's text for it is matched in FetchListed, and may have changed", err)
	}
}

// The HTTP client's limit on a TLS handshake fails with a type it does not
// export: "TLS handshake timeout" is all that tells it from a store that
// went silent later.
func TestTheHTTPClientsHandshakeTimeoutIsRecognisedByItsText(t *testing.T) {
	// A server that takes the connection and says nothing.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	held := make(chan net.Conn, 16)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				close(held)
				return
			}
			held <- conn
		}
	}()
	defer func() {
		listener.Close()
		for conn := range held {
			conn.Close()
		}
	}()
	s3source.Limits(t, 300*time.Millisecond, time.Minute)
	driver := connect(t, fakeStore("https://"+listener.Addr().String()))
	_, err = driver.List(context.Background(), "", true)
	if err == nil || !strings.Contains(err.Error(), "did not answer within 300ms") {
		t.Errorf("got %v\nwant a failure that says the store did not answer within the time to connect: "+
			"the HTTP client's text for it is matched in failure, and may have changed", err)
	}
}

// An HTTP answer to HTTPS is recognised by the HTTP client's own error
// value, and by no text.
func TestAnHTTPAnswerToHTTPSIsRecognisedWithoutAStore(t *testing.T) {
	store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer store.Close()
	_, err := connect(t, fakeStore(strings.Replace(store.URL, "http://", "https://", 1))).List(context.Background(), "", true)
	if err == nil || !strings.Contains(err.Error(), "answered, and not with TLS") {
		t.Errorf("got %v, want a failure to reach the store that says it did not answer with TLS", err)
	}
}
