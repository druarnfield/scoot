// Package s3source is the driver of the file source kind s3 (file sources
// spec #394, sections 3 and 13; ADR 0028 as amended): it lists and fetches
// the objects of a bucket, or of a folder in one, on S3 or on a store that
// speaks its protocol. It reads and never writes.
//
// Its client is built from the source's own keys and nothing else: the
// SDK's configuration loader, which finds profiles, variables and roles, is
// never called, and the module that holds it is not part of scoot.
//
// It is the only package that imports the AWS SDK, and it imports neither
// DuckDB nor anything of scoot's but the driver interface.
package s3source

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/logging"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	"github.com/druarnfield/scoot/internal/filesource"
)

// Config is an s3 source with every value read.
type Config struct {
	Bucket string
	// Root is the folder in the bucket every name is under, without a slash
	// at either end; empty for the bucket itself.
	Root   string
	Region string
	// Endpoint is the URL of a store that is not S3 itself, or empty. Its
	// scheme says whether the connection is encrypted.
	Endpoint string
	// PathStyle asks for the bucket in the URL's path, not in its host name.
	PathStyle bool
	// The keys are the only credential. SessionToken may be empty.
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
	// The certificate keys, over HTTPS, as ADR 0017 means them:
	// TrustServerCertificate checks no certificate, HostNameInCertificate is
	// the name the certificate must hold in place of the host's, Certificate
	// is the path of a CA file that replaces the system's, and TLSMin is the
	// lowest TLS version taken, "1.0" to "1.3", or empty for 1.2.
	TrustServerCertificate bool
	HostNameInCertificate  string
	Certificate            string
	TLSMin                 string
}

// The limits no setting changes (ADR 0028, ADR 0020). They are variables so
// that a test can wait less.
var (
	// connectWithin is how long reaching the store may take, and how long
	// the one listing of Check may take in all.
	connectWithin = 30 * time.Second
	// silence is how long the store may send nothing while it is asked for
	// something, before the connection is taken for lost.
	silence = time.Minute
	// pageSize is how many names one page of a listing is asked to hold;
	// zero leaves it to the store, which gives a thousand.
	pageSize int32
)

// Part is the part of reaching a source that a failure is of.
type Part string

const (
	// PartReach is reaching the store: its name, its port, the first bytes.
	PartReach Part = "reach the store"
	// PartCertificate is the check of the store's certificate.
	PartCertificate Part = "check the store's certificate"
	// PartKey is the store's check of the access key and of the signature
	// made with its secret.
	PartKey Part = "sign in with the access key"
	// PartRegion is the store's check of the region a request is signed for.
	PartRegion Part = "use the region"
	// PartRoot is the listing of the bucket.
	PartRoot Part = "list the bucket"
)

// Error is why a source could not be reached, and at which step.
type Error struct {
	Part Part
	// Refused says the store answered the access key with a no: asking
	// again would be refused again.
	Refused bool
	text    string
	err     error
}

func (e *Error) Error() string { return e.text }
func (e *Error) Unwrap() error { return e.err }

func failed(part Part, err error, format string, args ...any) *Error {
	return &Error{Part: part, text: fmt.Sprintf(format, args...), err: err}
}

// Driver reaches one s3 source. Close may be called beside any other call.
type Driver struct {
	cfg       Config
	client    *s3.Client
	transport *http.Transport
	// The limits as they were when the driver was made: its connections
	// outlive a call, and go by these.
	connectWithin, silence time.Duration
	// alive ends when the driver is closed, and with it every call.
	alive  context.Context
	close  context.CancelFunc
	closed sync.Once
}

var (
	_ filesource.Driver        = (*Driver)(nil)
	_ filesource.ListedFetcher = (*Driver)(nil)
)

// logger is where the SDK's own lines go: nowhere. A read of an object that
// was uploaded in parts makes it warn that the checksum of such an object is
// not checked, on every read, and no line of the SDK's belongs in a run log.
var logger logging.Logger = logging.Nop{}

// Connect makes the driver of a source. It sends nothing: Check does. The
// error is an *Error, of a certificate key that cannot be used.
func Connect(_ context.Context, cfg Config) (*Driver, error) {
	secure, err := cfg.tls()
	if err != nil {
		return nil, err
	}
	limit, quiet := connectWithin, silence
	dialer := &net.Dialer{Timeout: limit}
	alive, done := context.WithCancel(context.Background())
	transport := &http.Transport{
		// No proxy is read from the environment: the source file names
		// everything the connection goes by.
		Proxy: nil,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			// The transport goes on with a dial, and the TLS handshake after
			// it, when the call that wanted the connection was cancelled. The
			// driver's close ends both.
			ctx, cancel := context.WithCancel(ctx)
			defer cancel()
			defer context.AfterFunc(alive, cancel)()
			conn, err := dialer.DialContext(ctx, network, address)
			if err != nil {
				return nil, err
			}
			return &watched{Conn: conn, silence: quiet, forget: context.AfterFunc(alive, func() { _ = conn.Close() })}, nil
		},
		TLSClientConfig:     secure,
		TLSHandshakeTimeout: limit,
		MaxIdleConnsPerHost: 2,
		IdleConnTimeout:     30 * time.Second,
	}
	options := s3.Options{
		Region:       cfg.Region,
		UsePathStyle: cfg.PathStyle,
		// The keys given, and no chain that could find others.
		Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{AccessKeyID: cfg.AccessKeyID, SecretAccessKey: cfg.SecretAccessKey, SessionToken: cfg.SessionToken}, nil
		}),
		HTTPClient: &http.Client{Transport: transport},
		// A lost connection is tried again by the extract, on a new
		// connection and three times in all (ADR 0020): the SDK's own
		// attempts would multiply those.
		Retryer: aws.NopRetryer{},
		// The SDK checks a response against the checksum the store holds
		// only when it is told to, and the default that tells it is filled
		// in by the configuration loader this package never calls.
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenSupported,
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		// The warning on every read of an object uploaded in parts.
		DisableLogOutputChecksumValidationSkipped: true,
		Logger: logger,
	}
	if cfg.Endpoint != "" {
		options.BaseEndpoint = aws.String(cfg.Endpoint)
	}
	return &Driver{cfg: cfg, client: s3.New(options), transport: transport, alive: alive, close: done, connectWithin: limit, silence: quiet}, nil
}

// watched is a connection on which no read and no write may wait longer
// than the silence allowed: one that does fails, and the call it was made
// for with it. Every wait on the network after the dial is one of the two.
type watched struct {
	net.Conn
	silence time.Duration
	// forget takes the connection off what the driver's close closes.
	forget func() bool
}

func (w *watched) Close() error {
	w.forget()
	return w.Conn.Close()
}

func (w *watched) Read(p []byte) (int, error) {
	_ = w.SetReadDeadline(time.Now().Add(w.silence))
	return w.Conn.Read(p)
}

func (w *watched) Write(p []byte) (int, error) {
	_ = w.SetWriteDeadline(time.Now().Add(w.silence))
	return w.Conn.Write(p)
}

// tlsVersions are the values of TLSMin.
var tlsVersions = map[string]uint16{
	"": tls.VersionTLS12, "1.0": tls.VersionTLS10, "1.1": tls.VersionTLS11, "1.2": tls.VersionTLS12, "1.3": tls.VersionTLS13,
}

// tls is the TLS settings the certificate keys ask for.
func (c Config) tls() (*tls.Config, error) {
	lowest, known := tlsVersions[c.TLSMin]
	if !known {
		return nil, failed(PartCertificate, nil, "tls_min %q is not a TLS version: 1.0, 1.1, 1.2 or 1.3", c.TLSMin)
	}
	out := &tls.Config{MinVersion: lowest, ServerName: c.HostNameInCertificate, InsecureSkipVerify: c.TrustServerCertificate} //nolint:gosec // trust_server_certificate: true is the author's choice (ADR 0017), and doctor says it is in force
	if c.Certificate == "" || c.TrustServerCertificate {
		return out, nil
	}
	text, err := os.ReadFile(c.Certificate)
	if err != nil {
		var in *os.PathError
		if errors.As(err, &in) {
			err = in.Err
		}
		return nil, failed(PartCertificate, err, "the CA file %s could not be read: %s", c.Certificate, err)
	}
	out.RootCAs = x509.NewCertPool()
	if strings.EqualFold(c.Certificate[max(0, len(c.Certificate)-4):], ".der") {
		ca, err := x509.ParseCertificate(text)
		if err != nil {
			return nil, failed(PartCertificate, err, "the CA file %s holds no certificate in DER form: %s", c.Certificate, err)
		}
		out.RootCAs.AddCert(ca)
		return out, nil
	}
	found := 0
	for block, rest := pem.Decode(text); block != nil; block, rest = pem.Decode(rest) {
		if block.Type != "CERTIFICATE" {
			continue
		}
		ca, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, failed(PartCertificate, err, "the CA file %s holds a certificate that cannot be read: %s", c.Certificate, err)
		}
		out.RootCAs.AddCert(ca)
		found++
	}
	if found == 0 {
		return nil, failed(PartCertificate, nil, "the CA file %s holds no certificate", c.Certificate)
	}
	return out, nil
}

// Close ends every call under way, which then fails, and gives up the
// connections. It sends the store nothing, so it waits on nothing.
func (d *Driver) Close() error {
	d.closed.Do(func() {
		d.close()
		d.transport.CloseIdleConnections()
	})
	return nil
}

// during is the context of one call: the caller's, ended as well when the
// driver is closed.
func (d *Driver) during(ctx context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(d.alive, cancel)
	return ctx, func() { stop(); cancel() }
}

// key is an object's key, by its name under the root.
func (d *Driver) key(name string) string {
	if d.cfg.Root == "" {
		return name
	}
	return d.cfg.Root + "/" + name
}

// store is what a message calls the store: its endpoint, or S3 in the
// region.
func (d *Driver) store() string {
	if d.cfg.Endpoint != "" {
		return d.cfg.Endpoint
	}
	return "S3 in " + d.cfg.Region
}

// Check lists the root once, one name of it, and reads nothing else. The
// error is an *Error, or the context's cause. A folder that holds nothing
// is not told from one that is not there: a bucket has no folders, only
// names.
func (d *Driver) Check(ctx context.Context) error {
	ctx, done := d.during(ctx)
	defer done()
	limited, cancel := context.WithTimeoutCause(ctx, d.connectWithin, fmt.Errorf("%s did not answer within %s", d.store(), d.connectWithin))
	defer cancel()
	page, err := d.client.ListObjectsV2(limited, &s3.ListObjectsV2Input{
		Bucket: aws.String(d.cfg.Bucket), Prefix: aws.String(d.key("")), MaxKeys: aws.Int32(1),
	})
	if err == nil {
		if err := d.notTheBucket(page); err != nil {
			return failed(PartRoot, nil, "%s", err)
		}
		return nil
	}
	if limited.Err() != nil && ctx.Err() == nil {
		return failed(PartReach, err, "%s", context.Cause(limited))
	}
	return d.unreached(ctx, err)
}

// notTheBucket is the error of an answer that is not a listing of the
// bucket asked for, or nil. A store that takes the bucket in the URL's path,
// asked for it at a host name of the bucket's own, sees a request for its
// top: it answers with its buckets, and the SDK reads that as a listing
// that holds no name. Taken for one, it would be an empty folder.
func (d *Driver) notTheBucket(page *s3.ListObjectsV2Output) error {
	if got := aws.ToString(page.Name); got != d.cfg.Bucket {
		return fmt.Errorf("%s did not answer with a listing of the bucket %s%s", d.store(), d.cfg.Bucket, d.styleHint())
	}
	return nil
}

// answer is what the store said of a request it refused: the code of its
// error, its words, and the HTTP status.
type answer struct {
	code, message string
	status        int
}

func answered(err error) (answer, bool) {
	var api smithy.APIError
	var response *smithyhttp.ResponseError
	out := answer{}
	if errors.As(err, &response) {
		out.status = response.HTTPStatusCode()
	}
	if !errors.As(err, &api) {
		return out, out.status != 0
	}
	out.code, out.message = api.ErrorCode(), strings.TrimSpace(api.ErrorMessage())
	return out, true
}

// said words an answer for a message.
func (a answer) said() string {
	switch {
	case a.code != "" && a.message != "":
		return fmt.Sprintf("%s (%s)", a.message, a.code)
	case a.code != "":
		return a.code
	}
	return fmt.Sprintf("HTTP status %d", a.status)
}

// lost says the answer is one a new attempt may cure: the store's own
// failure, or its asking for fewer requests.
func (a answer) lost() bool {
	return a.status >= 500 || a.status == http.StatusTooManyRequests || a.status == http.StatusRequestTimeout ||
		a.code == "SlowDown" || a.code == "RequestTimeout"
}

// The store's codes for a key it does not take, and for a region it does
// not sign for.
var (
	keyRefused  = []string{"InvalidAccessKeyId", "SignatureDoesNotMatch", "ExpiredToken", "InvalidToken", "TokenRefreshRequired", "InvalidClientTokenId"}
	wrongRegion = []string{"AuthorizationHeaderMalformed", "IllegalLocationConstraintException", "PermanentRedirect"}
)

// unreached is why the root could not be listed, as an *Error that says
// which step failed; the context's cause when that is what ended it; and
// the error of a lost connection when the driver was closed under the call.
func (d *Driver) unreached(ctx context.Context, err error) error {
	switch {
	case d.alive.Err() != nil:
		return filesource.Lost(errors.New("the connection to the store was closed"))
	case ctx.Err() != nil:
		return context.Cause(ctx)
	}
	said, ok := answered(err)
	switch {
	case !ok:
		return d.unanswered(err)
	case slices.Contains(keyRefused, said.code):
		out := failed(PartKey, err, "%s refused the access key %s: %s", d.store(), d.cfg.AccessKeyID, said.said())
		out.Refused = true
		return out
	case slices.Contains(wrongRegion, said.code):
		return failed(PartRegion, err, "%s refused a request signed for the region %s: %s", d.store(), d.cfg.Region, said.said())
	case said.code == "NoSuchBucket" || said.code == "InvalidBucketName":
		return failed(PartRoot, err, "%s has no bucket %s: %s%s", d.store(), d.cfg.Bucket, said.said(), d.styleHint())
	case said.code == "AccessDenied" || said.status == http.StatusForbidden:
		return failed(PartRoot, err, "the access key %s may not list the bucket %s: %s", d.cfg.AccessKeyID, d.cfg.Bucket, said.said())
	}
	return failed(PartRoot, err, "%s did not list the bucket %s: %s%s", d.store(), d.cfg.Bucket, said.said(), d.styleHint())
}

// styleHint is what a failure adds when the bucket was asked for by a host
// name of its own and the store may be one that wants it in the path.
func (d *Driver) styleHint() string {
	if d.cfg.PathStyle || d.cfg.Endpoint == "" {
		return ""
	}
	host := d.cfg.Endpoint
	if at, err := url.Parse(d.cfg.Endpoint); err == nil {
		host = at.Hostname()
	}
	return fmt.Sprintf("; path_style is false, so the bucket was asked for at the host %s.%s: a store that takes the bucket in the URL's path needs path_style: true", d.cfg.Bucket, host)
}

// unanswered words a request the store gave no answer to: it was not
// reached, or its certificate was not taken.
func (d *Driver) unanswered(err error) *Error {
	var (
		unknown  x509.UnknownAuthorityError
		name     x509.HostnameError
		invalid  x509.CertificateInvalidError
		verify   *tls.CertificateVerificationError
		record   tls.RecordHeaderError
		alert    tls.AlertError
		dns      *net.DNSError
		op       *net.OpError
		network  net.Error
		checking = "the certificate " + d.store() + " presents"
	)
	switch {
	case errors.As(err, &name):
		// The name asked for may be the bucket's own, which no store's
		// certificate holds unless it serves buckets by name.
		advice := "; give the name it holds as host_name_in_certificate"
		if hint := d.styleHint(); hint != "" && d.cfg.HostNameInCertificate == "" {
			advice = hint
		}
		return failed(PartCertificate, err, "%s does not name %s: %s%s", checking, name.Host, certificateNames(name.Certificate), advice)
	case errors.As(err, &unknown):
		from := "the system's CAs"
		if d.cfg.Certificate != "" {
			from = "the CA file " + d.cfg.Certificate
		}
		return failed(PartCertificate, err, "%s is signed by no authority among %s; give the CA that signed it as certificate", checking, from)
	case errors.As(err, &invalid), errors.As(err, &verify):
		return failed(PartCertificate, err, "%s was not accepted: %s", checking, innermost(err))
	case errors.As(err, &record), strings.Contains(err.Error(), "server gave HTTP response to HTTPS client"):
		return failed(PartReach, err, "%s answered, and not with TLS: an endpoint that is not encrypted is written http://", d.store())
	case errors.As(err, &alert):
		return failed(PartCertificate, err, "%s ended the TLS handshake: %s; tls_min sets the lowest version scoot offers", d.store(), innermost(err))
	case errors.As(err, &dns):
		return failed(PartReach, err, "the name %s could not be looked up: %s%s", dns.Name, dns.Err, d.styleHint())
	case errors.As(err, &op) && op.Op == "dial" && op.Timeout(),
		// The HTTP client's own limit on the handshake, which it has no type
		// for. It may end a Check a moment before the Check's own does.
		strings.Contains(err.Error(), "TLS handshake timeout"):
		return failed(PartReach, err, "%s did not answer within %s", d.store(), d.connectWithin)
	case errors.As(err, &network) && network.Timeout():
		return failed(PartReach, err, "%s sent nothing for %s", d.store(), d.silence)
	case errors.As(err, &op) && op.Err != nil:
		return failed(PartReach, err, "%s could not be reached: %s", d.store(), op.Err)
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		return failed(PartReach, err, "%s ended the connection before the end of its answer", d.store())
	}
	return failed(PartReach, err, "%s gave no answer scoot can read as a store's: %s%s", d.store(), innermost(err), d.styleHint())
}

// certificateNames words the names a certificate holds.
func certificateNames(c *x509.Certificate) string {
	if c == nil {
		return "it holds no name"
	}
	names := slices.Clone(c.DNSNames)
	for _, ip := range c.IPAddresses {
		names = append(names, ip.String())
	}
	if len(names) == 0 {
		return "it holds no name"
	}
	return "it names " + strings.Join(names, ", ")
}

// innermost is the last error of a chain: the SDK wraps a cause in the name
// of the operation, the request's id and the attempt, which say nothing to
// an author.
func innermost(err error) string {
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return err.Error()
		}
		err = next
	}
}

// failure words a call that failed after the source was reached. A
// connection that was lost, timed out or closed, and an answer that says
// the store itself failed, are marked lost: a new attempt may cure them.
func (d *Driver) failure(ctx context.Context, what string, err error) error {
	switch {
	case d.alive.Err() != nil:
		return filesource.Lost(fmt.Errorf("%s: the connection to the store was closed", what))
	case ctx.Err() != nil:
		return context.Cause(ctx)
	}
	said, ok := answered(err)
	switch {
	case !ok:
		// The library's own error stays out of the chain: the end of a
		// stream is under some of them, and is never the end of a file.
		return filesource.Lost(fmt.Errorf("%s: the connection was lost: %s", what, d.unanswered(err).text))
	case said.lost():
		return filesource.Lost(fmt.Errorf("%s: %s answered %s", what, d.store(), said.said()))
	}
	return fmt.Errorf("%s: %s answered %s", what, d.store(), said.said())
}

// List lists the objects whose names start with the prefix, every page of
// them, and with deep those of every folder below the prefix's own. A name
// that ends in a slash stands for a folder and is no data file.
func (d *Driver) List(ctx context.Context, prefix string, deep bool) ([]filesource.File, error) {
	ctx, done := d.during(ctx)
	defer done()
	under := d.key("")
	in := &s3.ListObjectsV2Input{Bucket: aws.String(d.cfg.Bucket), Prefix: aws.String(under + prefix)}
	if !deep {
		in.Delimiter = aws.String("/")
	}
	if pageSize > 0 {
		in.MaxKeys = aws.Int32(pageSize)
	}
	var out []filesource.File
	pages := s3.NewListObjectsV2Paginator(d.client, in)
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, d.failure(ctx, "the bucket "+d.cfg.Bucket+" could not be listed", err)
		}
		if err := d.notTheBucket(page); err != nil {
			return nil, err
		}
		for _, object := range page.Contents {
			key := aws.ToString(object.Key)
			if !strings.HasPrefix(key, under+prefix) || strings.HasSuffix(key, "/") {
				continue
			}
			out = append(out, filesource.File{
				Name: strings.TrimPrefix(key, under), Size: aws.ToInt64(object.Size),
				Modified: aws.ToTime(object.LastModified).UTC(), ETag: aws.ToString(object.ETag),
			})
		}
	}
	slices.SortFunc(out, func(a, b filesource.File) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// Fetch writes one object's bytes to into, whatever object has the name
// now. A file of a listing is fetched with FetchListed.
func (d *Driver) Fetch(ctx context.Context, name string, into io.Writer) error {
	return d.FetchListed(ctx, filesource.File{Name: name}, into)
}

// FetchListed writes to into the bytes of the object a listing gave: it
// asks for the ETag that was listed, and the store refuses when the name
// holds another object now (ADR 0020). The bytes are checked against the
// checksum the store holds for the object, where it holds one of the whole.
func (d *Driver) FetchListed(ctx context.Context, file filesource.File, into io.Writer) error {
	ctx, done := d.during(ctx)
	defer done()
	name := file.Name
	in := &s3.GetObjectInput{Bucket: aws.String(d.cfg.Bucket), Key: aws.String(d.key(name))}
	if file.ETag != "" {
		in.IfMatch = aws.String(file.ETag)
	}
	got, err := d.client.GetObject(ctx, in)
	if err != nil {
		said, _ := answered(err)
		switch {
		case ctx.Err() != nil:
		case said.code == "NoSuchKey" || said.status == http.StatusNotFound:
			return fmt.Errorf("%s is no longer there", name)
		case said.code == "PreconditionFailed" || said.status == http.StatusPreconditionFailed:
			return fmt.Errorf("%s changed while it was fetched: the object of that name is no longer the one that was listed, with the ETag %s; nothing of it is loaded: run again once it is whole", name, file.ETag)
		case said.code == "AccessDenied" || said.status == http.StatusForbidden:
			return fmt.Errorf("%s may not be read with the access key %s: %s", name, d.cfg.AccessKeyID, said.said())
		}
		return d.failure(ctx, name+" could not be fetched", err)
	}
	defer got.Body.Close()
	to := &written{to: into}
	_, err = io.Copy(to, got.Body)
	switch {
	case err == nil:
		return nil
	case to.err != nil:
		return to.err
	case ctx.Err() == nil && strings.Contains(err.Error(), "checksum did not match"):
		// Bytes that changed on the way are cured by another attempt, and
		// bytes that changed in the store are not: three attempts tell.
		return filesource.Lost(fmt.Errorf("%s could not be fetched: the bytes that arrived are not the ones the store holds a checksum of (%s)", name, innermost(err)))
	}
	return d.failure(ctx, name+" could not be fetched", err)
}

// written keeps the error of the writer a fetch writes to, which is not a
// failure of the source.
type written struct {
	to  io.Writer
	err error
}

func (w *written) Write(p []byte) (int, error) {
	n, err := w.to.Write(p)
	if err != nil && w.err == nil {
		w.err = err
	}
	return n, err
}
