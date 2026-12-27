package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/logging"
	"github.com/aws/smithy-go/middleware"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

// logs keeps what the SDK logs, to see whether it validated a checksum.
type logs struct {
	mu    sync.Mutex
	lines []string
}

func (l *logs) Logf(c logging.Classification, f string, v ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, string(c)+": "+fmt.Sprintf(f, v...))
}

func (l *logs) take() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := l.lines
	l.lines = nil
	return out
}

// runS3 uses aws-sdk-go-v2 only as ADR 0028 allows it: static keys, a base
// endpoint, a region, path-style addressing set by hand. No default chain:
// the client is built from s3.Options directly, so no profile, variable or
// instance role is read.
func runS3(args []string) error {
	fs := flag.NewFlagSet("s3", flag.ExitOnError)
	endpoint := fs.String("endpoint", "http://127.0.0.1:23870", "store endpoint")
	label := fs.String("label", "store", "name printed with each line")
	region := fs.String("region", "us-east-1", "region to sign for")
	caFile := fs.String("ca", "", "CA file for an https endpoint")
	container := fs.String("container", "", "container to pause for the stall trial")
	onlyGet := fs.String("only-get", "", "only GetObject this key, with the default validation")
	fs.Parse(args)

	access, secret := os.Getenv("SPIKE_S3_ACCESS"), os.Getenv("SPIKE_S3_SECRET")
	var httpClient *http.Client
	if *caFile != "" {
		pem, err := os.ReadFile(*caFile)
		if err != nil {
			return err
		}
		pool := x509.NewCertPool()
		pool.AppendCertsFromPEM(pem)
		httpClient = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
	}
	lg := &logs{}
	mk := func(mod func(*s3.Options)) *s3.Client {
		o := s3.Options{
			Region:       *region,
			BaseEndpoint: aws.String(*endpoint),
			UsePathStyle: true,
			Credentials:  credentials.NewStaticCredentialsProvider(access, secret, ""),
			Logger:       lg,
			APIOptions:   []func(*middleware.Stack) error{recordURL},
		}
		if httpClient != nil {
			o.HTTPClient = httpClient
		}
		if mod != nil {
			mod(&o)
		}
		return s3.New(o)
	}
	p := func(name string) string { return *label + ": " + name }
	ctx := context.Background()
	// c is what s3.New gives with no config.LoadDefaultConfig: both checksum
	// settings Unset. cWS sets them to WhenSupported, which is the default
	// only LoadDefaultConfig fills in.
	c := mk(nil)
	cWS := mk(func(o *s3.Options) {
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenSupported
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenSupported
	})
	clients := []struct {
		name string
		c    *s3.Client
	}{{"checksums unset", c}, {"checksums WhenSupported", cWS}}
	bucket := "test-bucket"
	if *onlyGet != "" {
		for _, cl := range clients {
			lg.take()
			got, crc, err := get(ctx, cl.c, bucket, *onlyGet, "")
			result(p("GetObject "+*onlyGet+", "+cl.name), err, fmt.Sprintf("%d bytes %q; checksum header %q; logged %v", len(got), got, crc, lg.take()))
		}
		return nil
	}

	err := retry(90*time.Second, func() error {
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		_, err := c.ListBuckets(cctx, &s3.ListBucketsInput{})
		return err
	})
	result(p("first request answered after docker run"), err, "after "+sinceStart())
	if err != nil {
		return err
	}

	_, err = c.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(bucket)})
	result(p("create bucket (path style)"), err, "")
	lg.take()

	// Seeding: one object with the checksum calculation on, one with it unset.
	_, err = cWS.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(bucket), Key: aws.String("in/small.csv"), Body: strings.NewReader(smallCSV)})
	result(p("put small.csv, checksum calculation WhenSupported"), err, "")
	_, err = c.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(bucket), Key: aws.String("in/nochecksum.csv"), Body: strings.NewReader(smallCSV)})
	result(p("put nochecksum.csv, checksum settings unset"), err, "")
	for i := 0; i < 5; i++ {
		_, err = c.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(bucket), Key: aws.String(fmt.Sprintf("in/part-%02d.csv", i)), Body: strings.NewReader(smallCSV)})
		if err != nil {
			break
		}
	}
	result(p("put five more"), err, "")
	stall := make([]byte, 64<<20)
	for i := range stall {
		stall[i] = byte(i * 13)
	}
	_, err = c.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(bucket), Key: aws.String("stall.bin"), Body: bytes.NewReader(stall)})
	result(p("put 64 MiB for the stall trial"), err, "")
	big := bigBlob()
	mpETag, err := multipartPut(ctx, c, bucket, "in/multipart.bin", big)
	result(p("multipart upload, 8 MiB in two parts, CRC32 asked for"), err, "ETag "+mpETag)

	// Listing with a page of two keys, to see the continuation token work.
	err = nil
	pages, n := 0, 0
	var sample string
	pg := s3.NewListObjectsV2Paginator(c, &s3.ListObjectsV2Input{Bucket: aws.String(bucket), Prefix: aws.String("in/"), MaxKeys: aws.Int32(2)})
	var etags = map[string]string{}
	for pg.HasMorePages() {
		out, perr := pg.NextPage(ctx)
		if perr != nil {
			err = perr
			break
		}
		pages++
		for _, o := range out.Contents {
			n++
			etags[*o.Key] = aws.ToString(o.ETag)
			if *o.Key == "in/small.csv" {
				sample = fmt.Sprintf("small.csv %dB LastModified %s ETag %s ChecksumAlgorithm %v", aws.ToInt64(o.Size), o.LastModified.Format(time.RFC3339Nano), aws.ToString(o.ETag), o.ChecksumAlgorithm)
			}
		}
	}
	result(p("ListObjectsV2, MaxKeys 2"), err, fmt.Sprintf("%d keys in %d pages; %s", n, pages, sample))

	h, err := c.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(bucket), Key: aws.String("in/small.csv"), ChecksumMode: types.ChecksumModeEnabled})
	if err == nil {
		result(p("HeadObject small.csv with checksum mode"), nil, fmt.Sprintf("LastModified %s ETag %s checksum %q type %q", h.LastModified.Format(time.RFC3339Nano), aws.ToString(h.ETag), sums(h.ChecksumCRC32, h.ChecksumCRC32C, h.ChecksumCRC64NVME, h.ChecksumSHA256), h.ChecksumType))
	} else {
		result(p("HeadObject with checksum mode"), err, "")
	}

	// Reads, with the checksum settings unset and with WhenSupported.
	for _, cl := range clients {
		for _, key := range []string{"in/small.csv", "in/nochecksum.csv", "in/multipart.bin"} {
			lg.take()
			got, crc, err := get(ctx, cl.c, bucket, key, etags[key])
			note := ""
			for _, l := range lg.take() {
				note += "; SDK logged: " + l
			}
			result(p("GetObject IfMatch, "+cl.name+": "+strings.TrimPrefix(key, "in/")), err, fmt.Sprintf("%d bytes sha256 %s; checksum header %q%s", len(got), sha(got), crc, note))
		}
	}
	_, _, err = get(ctx, c, bucket, "in/small.csv", `"0123456789abcdef0123456789abcdef"`)
	expectFail(p("GetObject IfMatch with a stale ETag"), err)
	var ae smithy.APIError
	if errors.As(err, &ae) {
		fmt.Printf("%-58s code %q\n", "  error code the store gave:", ae.ErrorCode())
	}

	// What an author can get wrong.
	_, _, err = get(ctx, c, bucket, "in/small.csv", "")
	result(p("path_style true: the URL sent"), err, lastURL())
	cVirt := mk(func(o *s3.Options) { o.UsePathStyle = false })
	_, _, err = get(ctx, cVirt, bucket, "in/small.csv", "")
	result(p("path_style false, endpoint an IP: the URL sent"), err, lastURL())
	cVirtName := mk(func(o *s3.Options) {
		o.UsePathStyle = false
		o.BaseEndpoint = aws.String(strings.Replace(*endpoint, "127.0.0.1", "localhost", 1))
	})
	_, _, err = get(ctx, cVirtName, bucket, "in/small.csv", "")
	if err != nil {
		expectFail(p("path_style false, endpoint localhost ("+lastURL()+")"), err)
	} else {
		result(p("path_style false, endpoint localhost"), nil, "the store answered "+lastURL())
	}
	cBad := mk(func(o *s3.Options) {
		o.Credentials = credentials.NewStaticCredentialsProvider(access, "not-the-secret", "")
	})
	_, _, err = get(ctx, cBad, bucket, "in/small.csv", "")
	expectFail(p("wrong secret key"), err)
	cRegion := mk(func(o *s3.Options) { o.Region = "eu-west-2" })
	_, _, err = get(ctx, cRegion, bucket, "in/small.csv", "")
	if err != nil {
		expectFail(p("region eu-west-2 against a store set to us-east-1"), err)
	} else {
		result(p("region eu-west-2 against a store set to us-east-1"), nil, "accepted: the store does not check the region")
	}
	if *caFile != "" {
		cNoCA := mk(func(o *s3.Options) { o.HTTPClient = &http.Client{} })
		_, _, err = get(ctx, cNoCA, bucket, "in/small.csv", "")
		expectFail(p("https without the test CA"), err)
	}

	if *container != "" {
		gctx, cancel := context.WithCancel(ctx)
		out, err := c.GetObject(gctx, &s3.GetObjectInput{Bucket: aws.String(bucket), Key: aws.String("stall.bin")})
		if err != nil {
			result(p("stall mid-fetch"), err, "")
		} else {
			stallTrial(p("stall mid-fetch (docker pause), 3s watchdog"), *container, aws.ToInt64(out.ContentLength), readLoop(out.Body), func() error { cancel(); return out.Body.Close() }, 3*time.Second)
		}
		cancel()
	}
	return nil
}

func get(ctx context.Context, c *s3.Client, bucket, key, ifMatch string) ([]byte, string, error) {
	in := &s3.GetObjectInput{Bucket: aws.String(bucket), Key: aws.String(key)}
	if ifMatch != "" {
		in.IfMatch = aws.String(ifMatch)
	}
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := c.GetObject(cctx, in)
	if err != nil {
		return nil, "", err
	}
	defer out.Body.Close()
	b, err := io.ReadAll(out.Body)
	return b, sums(out.ChecksumCRC32, out.ChecksumCRC32C, out.ChecksumCRC64NVME, out.ChecksumSHA256), err
}

func multipartPut(ctx context.Context, c *s3.Client, bucket, key string, data []byte) (string, error) {
	cr, err := c.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{Bucket: aws.String(bucket), Key: aws.String(key), ChecksumAlgorithm: types.ChecksumAlgorithmCrc32})
	if err != nil {
		return "", err
	}
	half := 5 << 20
	var parts []types.CompletedPart
	for i, chunk := range [][]byte{data[:half], data[half:]} {
		up, err := c.UploadPart(ctx, &s3.UploadPartInput{Bucket: aws.String(bucket), Key: aws.String(key), UploadId: cr.UploadId, PartNumber: aws.Int32(int32(i + 1)), Body: bytes.NewReader(chunk), ChecksumAlgorithm: types.ChecksumAlgorithmCrc32})
		if err != nil {
			return "", err
		}
		sum := up.ChecksumCRC32
		if sum == nil { // S3Mock does not return the part's checksum
			var be [4]byte
			binary.BigEndian.PutUint32(be[:], crc32.ChecksumIEEE(chunk))
			sum = aws.String(base64.StdEncoding.EncodeToString(be[:]))
		}
		parts = append(parts, types.CompletedPart{ETag: up.ETag, PartNumber: aws.Int32(int32(i + 1)), ChecksumCRC32: sum})
	}
	done, err := c.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{Bucket: aws.String(bucket), Key: aws.String(key), UploadId: cr.UploadId, MultipartUpload: &types.CompletedMultipartUpload{Parts: parts}})
	if err != nil {
		return "", err
	}
	return aws.ToString(done.ETag), nil
}

func sums(crc32, crc32c, crc64, sha256 *string) string {
	var out []string
	for _, x := range []struct {
		n string
		v *string
	}{{"CRC32", crc32}, {"CRC32C", crc32c}, {"CRC64NVME", crc64}, {"SHA256", sha256}} {
		if x.v != nil {
			out = append(out, x.n+" "+*x.v)
		}
	}
	return strings.Join(out, ", ")
}

var (
	urlMu   sync.Mutex
	urlLast string
)

func lastURL() string {
	urlMu.Lock()
	defer urlMu.Unlock()
	return urlLast
}

// recordURL keeps the URL of the last request sent, to see path or
// virtual-host style.
func recordURL(st *middleware.Stack) error {
	return st.Finalize.Add(middleware.FinalizeMiddlewareFunc("recordURL", func(ctx context.Context, in middleware.FinalizeInput, next middleware.FinalizeHandler) (middleware.FinalizeOutput, middleware.Metadata, error) {
		if r, ok := in.Request.(*smithyhttp.Request); ok {
			urlMu.Lock()
			urlLast = r.URL.Scheme + "://" + r.URL.Host + r.URL.Path
			urlMu.Unlock()
		}
		return next.HandleFinalize(ctx, in)
	}), middleware.After)
}
