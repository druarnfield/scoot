package oracle

import (
	"context"
	"database/sql/driver"
	"strings"
	"testing"

	"github.com/sijms/go-ora/v3/configurations"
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
