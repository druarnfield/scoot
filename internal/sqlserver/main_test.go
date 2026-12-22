//go:debug x509negativeserial=1

package sqlserver_test

import (
	"os"
	"testing"

	"github.com/druarnfield/scoot/internal/testdb"
)

func TestMain(m *testing.M) { os.Exit(testdb.Main(m)) }
