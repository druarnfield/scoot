package mssql

import (
	"context"
	"errors"
	"os"
	"runtime"
	"testing"

	mssqldb "github.com/microsoft/go-mssqldb"
)

// A login the server refuses under Windows authentication names the account
// Windows reports for the process (issue #506): the server's own message
// names one too, but not when it could not tell who was asking.
func TestAFailedWindowsLoginNamesTheAccountOfTheProcess(t *testing.T) {
	was := processAccount
	t.Cleanup(func() { processAccount = was })
	processAccount = func() string { return `CORP\svc_scoot` }

	refused := mssqldb.Error{Number: 18456, State: 1, Class: 14, Message: `Login failed for user 'CORP\svc_scoot'.`}
	untrusted := mssqldb.Error{Number: 18452, State: 1, Class: 14, Message: "Login failed. The login is from an untrusted domain and cannot be used with Integrated authentication."}
	cfg := Config{Host: "sql01", Port: 1433, Authentication: "windows"}

	err := failed(context.Background(), cfg, refused, connecting)
	if want := `the SQL Server at sql01:1433 refused the login of the Windows account CORP\svc_scoot: Login failed for user 'CORP\svc_scoot'. (SQL Server error 18456, state 1)`; err.Error() != want {
		t.Errorf("a refused login:\n got %s\nwant %s", err, want)
	}
	if !LoginRefused(err) {
		t.Error("a refused login is not LoginRefused")
	}

	err = failed(context.Background(), cfg, untrusted, connecting)
	if want := `the SQL Server at sql01:1433 refused the login of the Windows account CORP\svc_scoot: Login failed. The login is from an untrusted domain and cannot be used with Integrated authentication. (SQL Server error 18452, state 1)`; err.Error() != want {
		t.Errorf("an untrusted domain:\n got %s\nwant %s", err, want)
	}
	if !LoginRefused(err) {
		t.Error("a login the server could not check is not LoginRefused")
	}

	// An account Windows does not give is said to be unknown, not left out.
	processAccount = func() string { return "" }
	err = failed(context.Background(), cfg, refused, connecting)
	if want := `the SQL Server at sql01:1433 refused the login of the Windows account scoot runs as, whose name could not be read: Login failed for user 'CORP\svc_scoot'. (SQL Server error 18456, state 1)`; err.Error() != want {
		t.Errorf("an account with no name:\n got %s\nwant %s", err, want)
	}

	// With a user and a password the words are as they were, and so is a
	// failure after the login.
	processAccount = func() string { return `CORP\svc_scoot` }
	err = failed(context.Background(), Config{Host: "sql01", Port: 1433, User: "loader"}, mssqldb.Error{Number: 18456, State: 1, Class: 14, Message: "Login failed for user 'loader'."}, connecting)
	if want := "the SQL Server at sql01:1433 refused the login: Login failed for user 'loader'. (SQL Server error 18456, state 1)"; err.Error() != want {
		t.Errorf("a password login:\n got %s\nwant %s", err, want)
	}
	err = failed(context.Background(), cfg, mssqldb.Error{Number: 208, State: 1, Class: 16, Message: "Invalid object name 'dbo.orders'."}, reading)
	if want := "Invalid object name 'dbo.orders'. (SQL Server error 208, state 1)"; err.Error() != want {
		t.Errorf("a failed statement:\n got %s\nwant %s", err, want)
	}
}

// Windows may refuse to make the login before the server is sent one: the
// driver's error is then its own and not the server's, a call of Windows'
// with a bare code (third_party/go-mssqldb/integratedauth/winsspi). The
// account is named all the same.
func TestAWindowsLoginThatFailsBeforeTheServerNamesTheAccount(t *testing.T) {
	was := processAccount
	t.Cleanup(func() { processAccount = was })
	processAccount = func() string { return `CORP\svc_scoot` }
	account := Config{Host: "sql01", Port: 1433, Authentication: "windows"}
	password := Config{Host: "sql01", Port: 1433, User: "loader"}

	for what, c := range map[string]struct {
		cfg  Config
		err  string
		at   doing
		want string
	}{
		"Windows makes no login": {account, "InitialBytes InitializeSecurityContext failed 80090311", connecting,
			`could not connect to the SQL Server at sql01:1433 as the Windows account CORP\svc_scoot: InitialBytes InitializeSecurityContext failed 80090311`},
		// It was as the account that scoot would have connected.
		"the connection fails before the login": {account, "server does not support encryption", connecting,
			`could not connect to the SQL Server at sql01:1433 as the Windows account CORP\svc_scoot: server does not support encryption`},
		"a password login": {password, "server does not support encryption", connecting,
			"could not connect to the SQL Server at sql01:1433: server does not support encryption"},
		"after the login": {account, "sql: expected 1 destination argument", reading, "sql: expected 1 destination argument"},
	} {
		err := failed(context.Background(), c.cfg, errors.New(c.err), c.at)
		if err.Error() != c.want {
			t.Errorf("%s:\n got %s\nwant %s", what, err, c.want)
		}
		if LoginRefused(err) {
			t.Errorf("%s: the server refused no login, and LoginRefused says it did", what)
		}
	}
}

// Off Windows a connection under Windows authentication is refused before
// anything is dialled: the address is one nothing could answer.
func TestOnlyTheWindowsBinaryLogsInUnderWindowsAuthentication(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("scoot.exe logs in so: cmd/scoot/exe_authentication_windows_test.go")
	}
	// A user and a password beside it change nothing: there is no fallback.
	cfg := Config{Host: "sql01.invalid", Port: 1433, Database: "analytics", Authentication: "windows", User: "loader", Password: "a-password"}
	want := "could not connect to the SQL Server at sql01.invalid:1433: Windows authentication needs the Windows binary, scoot.exe; this binary is for " + runtime.GOOS
	if _, err := Connect(context.Background(), cfg); err == nil || err.Error() != want || LoginRefused(err) {
		t.Errorf("Connect: %v\nwant %s", err, want)
	}
	if _, err := OpenSession(context.Background(), nil, cfg); err == nil || err.Error() != want || LoginRefused(err) {
		t.Errorf("OpenSession: %v\nwant %s", err, want)
	}
}

// The driver's own NTLM login, which a user with a backslash gets off
// Windows, is refused by Windows when it names no workstation (issue #519:
// Actions run 53058565503), so the driver is always given one: the host's
// name, or a made-up one where the host gives none.
func TestTheDriverIsAlwaysGivenAWorkstation(t *testing.T) {
	was := hostName
	t.Cleanup(func() { hostName = was })
	own, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	for what, c := range map[string]struct {
		host func() (string, error)
		want string
	}{
		"the host's name":          {was, own},
		"a host with no name":      {func() (string, error) { return "", nil }, "localhost"},
		"a name that is not given": {func() (string, error) { return "", errors.New("no such file") }, "localhost"},
	} {
		hostName = c.host
		got, err := settings(Config{Host: "sql01", Port: 1433, User: `CORP\svc_scoot`, Password: "a-password"})
		if err != nil {
			t.Fatal(err)
		}
		if got.User != `CORP\svc_scoot` || got.Workstation != c.want {
			t.Errorf("%s: the driver is given the user %q and the workstation %q, want %q", what, got.User, got.Workstation, c.want)
		}
	}
}
