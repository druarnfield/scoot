package oracle

import (
	"context"
	"database/sql/driver"
	"strings"
	"testing"

	"github.com/sijms/go-ora/v3/configurations"
	"github.com/sijms/go-ora/v3/network"
)

// The driver panics while connecting to an Oracle 19c that turns native
// network encryption on. Scoot recovers: the caller gets could not connect,
// naming the server, and no panic.
func TestAPanicInTheDriversConnectIsCouldNotConnect(t *testing.T) {
	was := open
	t.Cleanup(func() { open = was })
	open = func(context.Context, *configurations.ConnectionConfig) (driver.Conn, error) {
		var cipher []byte
		_ = cipher[3] // as the driver does: an index out of range
		return nil, nil
	}
	_, err := Connect(context.Background(), nil, Config{Host: "db.example", Port: 1521, ServiceName: "S", User: "u", Password: "hidden-pw"})
	if err == nil {
		t.Fatal("no error")
	}
	if LoginRefused(err) {
		t.Errorf("a refused login: %v", err)
	}
	for _, want := range []string{"could not connect to the Oracle server at db.example:1521", "native network encryption"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not say %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "hidden-pw") || strings.Contains(err.Error(), "index out of range") {
		t.Errorf("error %q holds the password or the panic's own text", err)
	}
}

// given is what Connect hands the driver for a configuration, and the error
// Connect makes of what the driver answered.
func given(t *testing.T, cfg Config, answer error) (*configurations.ConnectionConfig, error) {
	t.Helper()
	was := open
	t.Cleanup(func() { open = was })
	var got *configurations.ConnectionConfig
	open = func(_ context.Context, c *configurations.ConnectionConfig) (driver.Conn, error) {
		got = c
		return nil, answer
	}
	cfg.Host, cfg.Port, cfg.ServiceName, cfg.User, cfg.Password = "db.example", 1521, "S", "u", "hidden-pw"
	_, err := Connect(context.Background(), nil, cfg)
	return got, err
}

// A source that sets no encryption key connects as it did before there were
// any: plain TCP, both native levels accepted, no wallet.
func TestWithNoEncryptionKeyTheDriverIsGivenItsDefaults(t *testing.T) {
	refused := &network.OracleError{ErrCode: refusedLevel}
	defaults, err := configurations.ParseConfig("oracle://u:hidden-pw@db.example:1521/S")
	if err != nil {
		t.Fatal(err)
	}
	c, _ := given(t, Config{}, refused)
	if c.SSL || c.Protocol != "tcp" || c.Wallet != nil || c.TLSConfig != nil || c.EncServiceLevel != 0 || c.IntServiceLevel != 0 {
		t.Errorf("not plain TCP with both levels accepted: %+v", c.SessionInfo)
	}
	if got, want := c.ConnectionData(), defaults.ConnectionData(); got != want {
		t.Errorf("the connect descriptor is\n%s\nwant the driver's own\n%s", got, want)
	}
}

// Oracle 12660 names the two keys in force, whichever of them met the
// refusal, and is no refused login.
func TestARefusedNativeLevelNamesTheTwoKeysInForce(t *testing.T) {
	refused := &network.OracleError{ErrCode: refusedLevel}
	for want, cfg := range map[string]Config{
		"native_encryption: accepted, data_integrity: accepted": {},
		"native_encryption: required, data_integrity: rejected": {NativeEncryption: "required", DataIntegrity: "rejected"},
	} {
		_, err := given(t, cfg, refused)
		if err == nil || LoginRefused(err) {
			t.Fatalf("error = %v, want could not connect", err)
		}
		for _, part := range []string{want, "could not connect to the Oracle server at db.example:1521", "ORA-12660"} {
			if !strings.Contains(err.Error(), part) {
				t.Errorf("error %q does not say %q", err, part)
			}
		}
	}
}
