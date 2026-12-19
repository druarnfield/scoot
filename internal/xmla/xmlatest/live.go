package xmlatest

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

// ServerKind is an SSAS server mode. Its value names the variables and the
// subtests of that mode.
type ServerKind string

const (
	Tabular          ServerKind = "tabular"
	Multidimensional ServerKind = "multidimensional"
)

// ServerKinds are the server modes the live suite runs against.
var ServerKinds = []ServerKind{Tabular, Multidimensional}

// The variables that say where real SSAS servers are. The host and the
// account serve both modes; each mode has variables of its own for the rest:
// SCOOT_TEST_SSAS_<MODE>_DATABASE, _NOROLE_DATABASE, and one of _PORT and
// _INSTANCE. A mode whose _DATABASE is unset has no server.
const (
	EnvLiveHost     = "SCOOT_TEST_SSAS_HOST"
	EnvLiveUser     = "SCOOT_TEST_SSAS_USER" // DOMAIN\user, or user@domain
	EnvLivePassword = "SCOOT_TEST_SSAS_PASSWORD"
	// An SSAS administrator, for the one case that processes a database.
	// Optional, and both or neither.
	EnvLiveAdminUser     = "SCOOT_TEST_SSAS_ADMIN_USER"
	EnvLiveAdminPassword = "SCOOT_TEST_SSAS_ADMIN_PASSWORD"
	// EnvLiveRequire names a mode whose server must be there: with it, a
	// missing server is an error and not a skip. The runner job sets it.
	EnvLiveRequire = "SCOOT_TEST_SSAS_REQUIRE"
)

func (k ServerKind) variable(name string) string {
	return "SCOOT_TEST_SSAS_" + strings.ToUpper(string(k)) + "_" + name
}

// DatabaseVariable is the variable that says whether the mode has a server.
func (k ServerKind) DatabaseVariable() string { return k.variable("DATABASE") }

// Account is a Windows account.
type Account struct{ User, Domain, Password string }

// accountOf splits a user written DOMAIN\user. One written user@domain stays
// whole.
func accountOf(user, password string) Account {
	if domain, name, ok := strings.Cut(user, `\`); ok {
		return Account{User: name, Domain: domain, Password: password}
	}
	return Account{User: user, Password: password}
}

// LiveServer is a real server, and the account and databases to use on it.
type LiveServer struct {
	Host string
	// One of Port and Instance is set.
	Port     int
	Instance string

	User, Domain, Password string
	// Admin is an administrator of the server, or the zero Account.
	Admin Account

	Database string
	// NoRoleDatabase is a database on the server that the account has no
	// role on, or empty.
	NoRoleDatabase string
}

// Account is the account as a source file writes it: DOMAIN\user, or
// user@domain.
func (s LiveServer) Account() string {
	if s.Domain == "" {
		return s.User
	}
	return s.Domain + `\` + s.User
}

// InternetSalesRows is how many rows the internet sales of Adventure Works
// have, in the sample databases of both server modes.
const InternetSalesRows = 60_398

// Live is the mode's real server and whether the variables name one. A server
// that is half named is an error.
func Live(mode ServerKind) (srv LiveServer, found bool, err error) {
	required := ServerKind(os.Getenv(EnvLiveRequire))
	if required != "" && required != Tabular && required != Multidimensional {
		return LiveServer{}, false, fmt.Errorf("%s is %q: it is %s or %s", EnvLiveRequire, required, Tabular, Multidimensional)
	}
	if os.Getenv(mode.DatabaseVariable()) == "" {
		if required == mode {
			return LiveServer{}, false, fmt.Errorf("%s requires a %s server, and %s is not set", EnvLiveRequire, mode, mode.DatabaseVariable())
		}
		return LiveServer{}, false, nil
	}
	for _, name := range []string{EnvLiveHost, EnvLiveUser, EnvLivePassword} {
		if os.Getenv(name) == "" {
			return LiveServer{}, false, fmt.Errorf("%s is set and %s is not", mode.DatabaseVariable(), name)
		}
	}

	adminUser, adminPassword := os.Getenv(EnvLiveAdminUser), os.Getenv(EnvLiveAdminPassword)
	if (adminUser == "") != (adminPassword == "") {
		return LiveServer{}, false, fmt.Errorf("set both or neither of %s and %s", EnvLiveAdminUser, EnvLiveAdminPassword)
	}

	account := accountOf(os.Getenv(EnvLiveUser), os.Getenv(EnvLivePassword))
	srv = LiveServer{
		Host:           os.Getenv(EnvLiveHost),
		Instance:       os.Getenv(mode.variable("INSTANCE")),
		User:           account.User,
		Domain:         account.Domain,
		Password:       account.Password,
		Admin:          accountOf(adminUser, adminPassword),
		Database:       os.Getenv(mode.DatabaseVariable()),
		NoRoleDatabase: os.Getenv(mode.variable("NOROLE_DATABASE")),
	}
	port := os.Getenv(mode.variable("PORT"))
	if (port == "") == (srv.Instance == "") {
		return LiveServer{}, false, fmt.Errorf("set one of %s and %s", mode.variable("PORT"), mode.variable("INSTANCE"))
	}
	if port != "" {
		if srv.Port, err = strconv.Atoi(port); err != nil {
			return LiveServer{}, false, fmt.Errorf("%s is %q, not a port number", mode.variable("PORT"), port)
		}
	}
	return srv, true, nil
}

// EnvLiveVM says that the servers are the Azure test VM's, and switches on
// the cases that only the VM can run. scripts/ssas-vm.sh sets it, and no CI
// job does.
const EnvLiveVM = "SCOOT_TEST_SSAS_VM"

// OnVM is the VM's server of a mode. Without the VM's variables the test is
// skipped; with them, a server that is not named fails it.
func OnVM(t testing.TB, mode ServerKind) LiveServer {
	t.Helper()
	if os.Getenv(EnvLiveVM) == "" {
		t.Skipf("not run against the SSAS test VM: %s is not set (make test-ssas)", EnvLiveVM)
	}
	srv, found, err := Live(mode)
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatalf("%s is set and %s is not", EnvLiveVM, mode.DatabaseVariable())
	}
	return srv
}
