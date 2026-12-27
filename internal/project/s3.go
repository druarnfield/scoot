package project

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/druarnfield/scoot/internal/engine"
)

// The rules of an s3 source file (file sources spec #394, sections 3 and 18;
// ADR 0028 as amended): a bucket and a region, always; a store's endpoint as
// a URL whose scheme says whether the connection is encrypted; static keys
// and nothing else for a credential; and the certificate keys of ADR 0017,
// which mean something over HTTPS alone.

func (c check) s3(s *S3Source) {
	for key, v := range map[string]Value[string]{
		"bucket": s.Bucket, "region": s.Region, "endpoint": s.Endpoint,
		"access_key_id": s.AccessKeyID, "host_name_in_certificate": s.HostNameInCertificate,
	} {
		if v.IsLiteral() && v.Literal == "" {
			c.add(v.Pos, "%s: must not be empty", key)
		}
	}
	// The secret itself is never repeated.
	if s.SecretAccessKey.IsLiteral() {
		c.add(s.SecretAccessKey.Pos, "secret_access_key: a literal secret access key is refused; give it as {env: NAME} and set that environment variable")
	}
	if s.SessionToken.IsLiteral() {
		c.add(s.SessionToken.Pos, "session_token: a literal session token is refused; give it as {env: NAME} and set that environment variable")
	}
	if b := s.Bucket; b.IsLiteral() && strings.Contains(b.Literal, "/") {
		c.add(b.Pos, "bucket: %q is not a bucket's name: give the bucket alone, and a folder in it as root", b.Literal)
	}
	switch root := s.Root; {
	case !root.IsLiteral():
	case root.Literal == "":
		c.add(root.Pos, "root: must not be empty; leave the key out for the whole bucket")
	case strings.HasPrefix(root.Literal, "/"):
		c.add(root.Pos, "root: %q starts with a slash: a folder in a bucket is written from the bucket, as %s", root.Literal, strings.Trim(root.Literal, "/"))
	}
	// What a reference holds is judged when it is read.
	plain := false
	if e := s.Endpoint; e.IsLiteral() && e.Literal != "" {
		fault := endpointFault(e.Literal)
		if fault != "" {
			c.add(e.Pos, "endpoint: %q %s", e.Literal, fault)
		}
		plain = fault == "" && unencrypted(e.Literal)
	}
	c.oneOf("tls_min", s.TLSMin, TLSVersions)
	c.certificateFile("certificate", s.Certificate)
	trusted := s.TrustServerCertificate.IsLiteral() && s.TrustServerCertificate.Literal
	if trusted && s.HostNameInCertificate.IsLiteral() && !plain {
		c.add(s.TrustServerCertificate.Pos, "trust_server_certificate: true cannot be combined with host_name_in_certificate; a trusted certificate is not checked against a name, so remove one of the two")
	}
	for _, p := range s.ineffective(plain, trusted) {
		c.add(p.at, "%s", p.message)
	}
}

// endpointFault says why a text is not the endpoint of a store, after the
// text itself; empty when it is one.
func endpointFault(text string) string {
	const shape = "is not the URL of a store: it starts with https:// or http://, which says whether the connection is encrypted, and then names the host and, where it has one of its own, the port"
	at, err := url.Parse(text)
	switch {
	case err != nil || (at.Scheme != "https" && at.Scheme != "http") || at.Host == "" || at.Hostname() == "":
		return shape
	case strings.Trim(at.Path, "/") != "" || at.RawQuery != "" || at.Fragment != "" || at.User != nil:
		return "holds more than the store's host and port: the bucket is the key bucket, and path_style says how it is asked for"
	}
	return ""
}

// unencrypted reports whether an endpoint is one over HTTP, which uses no
// TLS.
func unencrypted(endpoint string) bool {
	return strings.HasPrefix(strings.ToLower(endpoint), "http://")
}

// ineffective are the keys that can have no effect beside the others (ADR
// 0017), given whether the endpoint is known to be one over HTTP and whether
// the certificate is known to be trusted. The pair of trust and a host name
// is not here: validate judges it when both are literals.
func (s *S3Source) ineffective(plain, trusted bool) []ineffectiveKey {
	var out []ineffectiveKey
	if plain {
		for _, key := range []struct {
			name string
			at   Pos
		}{
			{"trust_server_certificate", s.TrustServerCertificate.Pos}, {"host_name_in_certificate", s.HostNameInCertificate.Pos},
			{"certificate", s.Certificate.Pos}, {"tls_min", s.TLSMin.Pos},
		} {
			if key.at != (Pos{}) {
				out = append(out, ineffectiveKey{key.at, key.name + ": it has no effect with an http:// endpoint, which uses no TLS; remove it, or give the endpoint as https://"})
			}
		}
		// In the order the file gives them.
		for i := range out {
			for j := i + 1; j < len(out); j++ {
				if out[j].at.Line < out[i].at.Line {
					out[i], out[j] = out[j], out[i]
				}
			}
		}
		return out
	}
	if trusted && s.Certificate.IsSet() {
		out = append(out, ineffectiveKey{s.Certificate.Pos, "certificate: it has no effect with trust_server_certificate: true, which checks no certificate; remove one of the two"})
	}
	return out
}

func (s *S3Source) refs(r *refs) {
	ref(r, s.Bucket)
	ref(r, s.Root)
	ref(r, s.Region)
	ref(r, s.Endpoint)
	ref(r, s.AccessKeyID)
	ref(r, s.SecretAccessKey)
	ref(r, s.SessionToken)
	ref(r, s.TrustServerCertificate)
	ref(r, s.HostNameInCertificate)
	ref(r, s.Certificate)
	ref(r, s.TLSMin)
}

// ResolvedS3Source is an s3 source with every value read.
type ResolvedS3Source struct {
	Bucket string
	// Root is the folder in the bucket, without a slash at either end;
	// empty for the bucket itself.
	Root   string
	Region string
	// Endpoint is the URL of a store, or empty for S3 itself.
	Endpoint  string
	PathStyle bool
	// The keys, and nothing else, are the credential. SessionToken is empty
	// when none is given.
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
	// The certificate keys, which mean something over HTTPS alone. TLSMin
	// is one of TLSVersions or empty.
	TrustServerCertificate bool
	HostNameInCertificate  string
	Certificate            string
	TLSMin                 string
}

// Unencrypted reports whether the source is reached over HTTP.
func (s ResolvedS3Source) Unencrypted() bool { return unencrypted(s.Endpoint) }

// ResolveAt reads the source's values. The problems are reported against
// the source file at path.
func (s *S3Source) ResolveAt(path string, lookup Lookup) (ResolvedS3Source, []engine.Problem) {
	r := &resolver{lookup: lookup, path: path}
	out := ResolvedS3Source{
		Bucket:                 resolve(r, "bucket", s.Bucket, ""),
		Root:                   resolve(r, "root", s.Root, ""),
		Region:                 resolve(r, "region", s.Region, ""),
		Endpoint:               resolve(r, "endpoint", s.Endpoint, ""),
		PathStyle:              s.PathStyle,
		AccessKeyID:            resolve(r, "access_key_id", s.AccessKeyID, ""),
		SecretAccessKey:        resolve(r, "secret_access_key", s.SecretAccessKey, ""),
		SessionToken:           resolve(r, "session_token", s.SessionToken, ""),
		TrustServerCertificate: resolve(r, "trust_server_certificate", s.TrustServerCertificate, false),
		HostNameInCertificate:  resolve(r, "host_name_in_certificate", s.HostNameInCertificate, ""),
		Certificate:            resolve(r, "certificate", s.Certificate, ""),
		TLSMin:                 r.oneOf("tls_min", s.TLSMin, TLSVersions, ""),
	}
	// What validate judges of a literal is judged here of a variable.
	if s.Bucket.IsRef() && strings.Contains(out.Bucket, "/") {
		r.add(s.Bucket.Pos, fmt.Sprintf("bucket: the variable %s does not hold a bucket's name: give the bucket alone, and a folder in it as root", s.Bucket.Env))
	}
	if s.Root.IsRef() && strings.HasPrefix(out.Root, "/") {
		r.add(s.Root.Pos, fmt.Sprintf("root: the variable %s holds a folder that starts with a slash: a folder in a bucket is written from the bucket", s.Root.Env))
	}
	out.Root = strings.TrimRight(out.Root, "/")
	if s.Endpoint.IsRef() && out.Endpoint != "" && endpointFault(out.Endpoint) != "" {
		r.add(s.Endpoint.Pos, fmt.Sprintf("endpoint: the variable %s does not hold the URL of a store, which starts with https:// or http:// and names the host, and nothing after it", s.Endpoint.Env))
	}
	if s.Endpoint.IsRef() || s.TrustServerCertificate.IsRef() {
		if out.TrustServerCertificate && s.HostNameInCertificate.IsSet() && !out.Unencrypted() {
			r.add(s.HostNameInCertificate.Pos, "host_name_in_certificate: it has no effect with trust_server_certificate true; give one or the other")
		}
		for _, p := range s.ineffective(out.Unencrypted(), out.TrustServerCertificate) {
			r.add(p.at, p.message)
		}
	}
	return out, r.problems
}
