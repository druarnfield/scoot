package mssql

import (
	"strings"
	"testing"
)

// The advice after a certificate refusal is in the project file's own keys.
func TestTheCertificateAdviceNamesTheProjectFilesKeys(t *testing.T) {
	for _, key := range []string{"host_name_in_certificate", "trust_server_certificate", "SSL_CERT_FILE"} {
		if !strings.Contains(CertificateAdvice, key) {
			t.Errorf("the advice does not name %s: %q", key, CertificateAdvice)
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
