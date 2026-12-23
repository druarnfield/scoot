package mssql

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// Each text the driver refuses a handshake with (issue #203), and the advice
// under the settings in force. The refusals the test servers can make are
// tested against them (encryption_test.go).
func TestTheAdviceAfterARefusedHandshakeNamesOnlyWhatCanHelp(t *testing.T) {
	const (
		x509      = "TLS Handshake failed: tls: failed to verify certificate: x509: "
		unknown   = x509 + "certificate signed by unknown authority"
		noAddress = x509 + "cannot validate certificate for 10.0.0.1 because it doesn't contain any IP SANs"
		noNames   = x509 + "certificate is not valid for any names, but wanted to match db"
		legacy    = x509 + "certificate relies on legacy Common Name field, use SANs instead"
		otherName = x509 + "certificate is valid for db1, not db"
		expired   = x509 + "certificate has expired or is not yet valid: current time 2026-12-23T00:00:00Z is after 2025-01-01T00:00:00Z"
		unread    = "TLS Handshake failed: tls: failed to parse certificate from server: x509: malformed certificate"
		closed    = "TLS Handshake failed: cannot read handshake packet: EOF"
		reset     = "TLS Handshake failed: cannot read handshake packet: read tcp 127.0.0.1:54500->127.0.0.1:1433: read: connection reset by peer"
		silent    = "TLS Handshake failed: cannot read handshake packet: read tcp 127.0.0.1:54500->127.0.0.1:1433: i/o timeout"
	)
	const (
		env, ca, pin, name, trust = "SSL_CERT_FILE", "the file certificate names", "et server_certificate to", "host_name_in_certificate to", "trust_server_certificate: true"
		off, tds8, low            = "encrypt is disable", "encrypt is strict", "tls_min is"
	)
	every := []string{env, ca, pin, name, trust, off, tds8, low}
	for what, c := range map[string]struct {
		cfg  Config
		text string
		want []string
	}{
		"unknown issuer":                        {Config{}, unknown, []string{env, trust}},
		"unknown issuer, optional":              {Config{Encrypt: "optional"}, unknown, []string{env, trust}},
		"unknown issuer, strict":                {Config{Encrypt: "strict"}, unknown, []string{env}},
		"unknown issuer, certificate":           {Config{Certificate: "ca.pem"}, unknown, []string{ca, trust}},
		"unknown issuer, certificate, strict":   {Config{Certificate: "ca.pem", Encrypt: "strict"}, unknown, []string{ca}},
		"no address":                            {Config{}, noAddress, []string{name, pin, trust}},
		"no address, strict":                    {Config{Encrypt: "strict"}, noAddress, []string{name, pin}},
		"no names":                              {Config{}, noNames, []string{pin, trust}},
		"only a common name":                    {Config{HostNameInCertificate: "db"}, legacy, []string{pin, trust}},
		"another name":                          {Config{}, otherName, []string{name, trust}},
		"expired":                               {Config{}, expired, []string{pin, trust}},
		"a certificate that cannot be read":     {Config{}, unread, nil},
		"the same, trusted":                     {Config{TrustServerCertificate: true}, unread, nil},
		"the same, pinned":                      {Config{ServerCertificate: "s.pem"}, unread, nil},
		"a certificate text under disable":      {Config{Encrypt: "disable"}, unknown, []string{off}},
		"closed under disable":                  {Config{Encrypt: "disable"}, closed, []string{off}},
		"reset under disable":                   {Config{Encrypt: "disable"}, reset, []string{off}},
		"closed under tls_min":                  {Config{TLSMin: "1.3"}, closed, []string{low}},
		"closed under tls_min, optional":        {Config{TLSMin: "1.3", Encrypt: "optional"}, closed, []string{low}},
		"closed under the lowest tls_min":       {Config{TLSMin: "1.0"}, closed, nil},
		"closed under strict":                   {Config{Encrypt: "strict"}, "TLS Handshake failed: EOF", []string{tds8}},
		"closed under strict and tls_min":       {Config{Encrypt: "strict", TLSMin: "1.2"}, "TLS Handshake failed: EOF", []string{tds8}},
		"closed with no key":                    {Config{}, closed, nil},
		"a server that does not answer in time": {Config{Encrypt: "disable", TLSMin: "1.3"}, silent, nil},
		"a handshake is not what failed":        {Config{Encrypt: "disable"}, "read tcp: connection reset by peer", nil},
	} {
		c.cfg.Host, c.cfg.Port = "db", 1433
		got := failed(context.Background(), c.cfg, errors.New(c.text), connecting).Error()
		if !strings.HasPrefix(got, "could not connect to the SQL Server at db:1433: ") {
			t.Errorf("%s: %q does not say it could not connect", what, got)
		}
		for _, advice := range every {
			if has, want := strings.Contains(got, advice), slices.Contains(c.want, advice); has != want {
				t.Errorf("%s: advises %q: %t, want %t: %s", what, advice, has, want, got)
			}
		}
	}
}

// Only a timed-out wait says another holder has the lock. The other
// negative codes of sp_getapplock are the request failing, and must not be
// reported as a lock that is held.
func TestALockRequestThatFailedIsAnErrorNotALockSomeoneHolds(t *testing.T) {
	for rc, want := range map[int64]struct {
		granted bool
		failed  bool
	}{0: {true, false}, 1: {true, false}, -1: {false, false}, -2: {false, true}, -3: {false, true}, -999: {false, true}} {
		granted, err := lockResult(rc)
		if granted != want.granted || (err != nil) != want.failed {
			t.Errorf("return code %d: granted %t, error %v; want granted %t, an error %t", rc, granted, err, want.granted, want.failed)
		}
	}
}
