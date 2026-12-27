// Package s3test puts data files in the S3-compatible store of the tests
// (compose.yaml) and says how to reach it. Only tests import it. It talks
// to the store with a client of its own, so that what the driver reads was
// not put there by the driver's own code.
package s3test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/druarnfield/scoot/internal/s3source"
	"github.com/druarnfield/scoot/internal/testdb"
)

// Bucket is the one bucket the tests use. Each test keeps to a folder of
// its own in it.
const Bucket = "scoot-test"

// Store is the store of the tests, over HTTP or over HTTPS: the two are two
// stores, and hold different objects.
type Store struct {
	// Endpoint is its URL.
	Endpoint string
	// Host and Port are the endpoint's.
	Host string
	Port int
	// Secret is the secret of its access key, testdb.S3KeyID.
	Secret string
	// CA is the path of the CA file that signed its certificate; empty
	// over HTTP.
	CA string
}

// Find is the store over HTTP, or skips the test when there is none.
func Find(t testing.TB) Store {
	t.Helper()
	host, port, _, secret := testdb.S3Store(t)
	return Store{Endpoint: fmt.Sprintf("http://%s:%d", host, port), Host: host, Port: port, Secret: secret}.ready(t)
}

// FindTLS is the store over HTTPS, or skips the test when there is none.
func FindTLS(t testing.TB) Store {
	t.Helper()
	host, _, port, secret := testdb.S3Store(t)
	return Store{Endpoint: fmt.Sprintf("https://%s:%d", host, port), Host: host, Port: port, Secret: secret,
		CA: testdb.SQLServerTLSFixture("ca.pem")}.ready(t)
}

// client is a client of the test's own on the store.
func (s Store) client(t testing.TB) *s3.Client {
	t.Helper()
	transport := &http.Transport{}
	if s.CA != "" {
		pem, err := os.ReadFile(s.CA)
		if err != nil {
			t.Fatal(err)
		}
		pool := x509.NewCertPool()
		pool.AppendCertsFromPEM(pem)
		transport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	t.Cleanup(transport.CloseIdleConnections)
	return s3.New(s3.Options{
		Region: testdb.S3Region, BaseEndpoint: aws.String(s.Endpoint), UsePathStyle: true,
		Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{AccessKeyID: testdb.S3KeyID, SecretAccessKey: s.Secret}, nil
		}),
		HTTPClient: &http.Client{Transport: transport, Timeout: time.Minute},
		// The store keeps the checksum an object is put with.
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenSupported,
	})
}

// ready makes the bucket when the store does not have it yet.
func (s Store) ready(t testing.TB) Store {
	t.Helper()
	_, err := s.client(t).CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket:                    aws.String(Bucket),
		CreateBucketConfiguration: &types.CreateBucketConfiguration{LocationConstraint: types.BucketLocationConstraint(testdb.S3Region)},
	})
	var mine *types.BucketAlreadyOwnedByYou
	var exists *types.BucketAlreadyExists
	if err != nil && !errors.As(err, &mine) && !errors.As(err, &exists) {
		t.Fatalf("the bucket %s could not be made in the store at %s: %v", Bucket, s.Endpoint, err)
	}
	return s
}

// Config reaches a folder of the bucket with the store's key, the bucket in
// the path, and over HTTPS the CA that signed its certificate.
func (s Store) Config(root string) s3source.Config {
	return s3source.Config{
		Bucket: Bucket, Root: root, Region: testdb.S3Region, Endpoint: s.Endpoint, PathStyle: true,
		AccessKeyID: testdb.S3KeyID, SecretAccessKey: s.Secret, Certificate: s.CA,
	}
}

// File is one object to put in the store. When it was modified is the
// store's to say: the time it was put.
type File struct {
	// Name is the file's name under the root, with / between folders.
	Name    string
	Content []byte
}

// Root makes a folder of the test's own in the bucket, puts the files in
// it and returns it. What it holds is removed when the test ends.
func (s Store) Root(t testing.TB, files ...File) string {
	t.Helper()
	random := make([]byte, 6)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	root := "t-" + hex.EncodeToString(random)
	t.Cleanup(func() { s.empty(t, root) })
	for _, f := range files {
		s.Put(t, root, f)
	}
	return root
}

// Put puts one object under a root, in place of the one of its name.
func (s Store) Put(t testing.TB, root string, f File) {
	t.Helper()
	_, err := s.client(t).PutObject(context.Background(), &s3.PutObjectInput{
		Bucket: aws.String(Bucket), Key: aws.String(root + "/" + f.Name), Body: bytes.NewReader(f.Content),
	})
	if err != nil {
		t.Fatalf("put %s: %v", f.Name, err)
	}
}

// PutInParts puts one object under a root as a multipart upload, each part
// but the last of 5 MiB or more: the store then holds a checksum of the
// parts' checksums and none of the whole.
func (s Store) PutInParts(t testing.TB, root, name string, parts ...[]byte) {
	t.Helper()
	ctx, client, key := context.Background(), s.client(t), aws.String(root+"/"+name)
	made, err := client.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
		Bucket: aws.String(Bucket), Key: key, ChecksumAlgorithm: types.ChecksumAlgorithmCrc32,
	})
	if err != nil {
		t.Fatalf("begin the upload of %s in parts: %v", name, err)
	}
	var done []types.CompletedPart
	for i, part := range parts {
		number := aws.Int32(int32(i + 1))
		up, err := client.UploadPart(ctx, &s3.UploadPartInput{
			Bucket: aws.String(Bucket), Key: key, UploadId: made.UploadId, PartNumber: number,
			Body: bytes.NewReader(part), ChecksumAlgorithm: types.ChecksumAlgorithmCrc32,
		})
		if err != nil {
			t.Fatalf("upload part %d of %s: %v", i+1, name, err)
		}
		done = append(done, types.CompletedPart{ETag: up.ETag, PartNumber: number, ChecksumCRC32: up.ChecksumCRC32})
	}
	_, err = client.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket: aws.String(Bucket), Key: key, UploadId: made.UploadId,
		MultipartUpload: &types.CompletedMultipartUpload{Parts: done},
	})
	if err != nil {
		t.Fatalf("end the upload of %s in parts: %v", name, err)
	}
}

// ETags are the ETags the store gives the objects of a root whose names
// start with a prefix, by name under the root.
func (s Store) ETags(t testing.TB, root, prefix string) map[string]string {
	t.Helper()
	listed, err := s.client(t).ListObjectsV2(context.Background(), &s3.ListObjectsV2Input{Bucket: aws.String(Bucket), Prefix: aws.String(root + "/" + prefix)})
	if err != nil {
		t.Fatalf("list %s: %v", prefix, err)
	}
	out := map[string]string{}
	for _, object := range listed.Contents {
		out[strings.TrimPrefix(aws.ToString(object.Key), root+"/")] = aws.ToString(object.ETag)
	}
	return out
}

// Remove removes one object of a root.
func (s Store) Remove(t testing.TB, root, name string) {
	t.Helper()
	_, err := s.client(t).DeleteObject(context.Background(), &s3.DeleteObjectInput{Bucket: aws.String(Bucket), Key: aws.String(root + "/" + name)})
	if err != nil {
		t.Fatalf("remove %s: %v", name, err)
	}
}

// empty removes every object of a root.
func (s Store) empty(t testing.TB, root string) {
	ctx, client := context.Background(), s.client(t)
	pages := s3.NewListObjectsV2Paginator(client, &s3.ListObjectsV2Input{Bucket: aws.String(Bucket), Prefix: aws.String(root + "/")})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			t.Logf("the test's objects under %s were not removed: %v", root, err)
			return
		}
		for _, object := range page.Contents {
			if _, err := client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(Bucket), Key: object.Key}); err != nil {
				t.Logf("the test's object %s was not removed: %v", aws.ToString(object.Key), err)
			}
		}
	}
}
