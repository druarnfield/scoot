package mssql

import (
	"context"
	"fmt"
	"runtime"
)

// Windows authentication (GLOSSARY; ADR 0028, amendment of 30 December
// 2026): the login is the Windows account the process runs as, which the
// driver's SSPI provider gives a connection that has no user. Only the
// Windows binary has that provider (windowsauth_windows.go). scoot asks for
// it by name and never falls back to it, nor from it to a password.

// windows is the value of Config.Authentication that asks for it. Any other
// value, the empty one included, is a user and a password.
const windows = "windows"

// WindowsAuthentication reports whether the login is the Windows account
// scoot runs as.
func (c Config) WindowsAuthentication() bool { return c.Authentication == windows }

// login is the user and the password the driver is given. Under Windows
// authentication both are empty, whatever the Config holds, and a binary
// that cannot log in so refuses before anything is dialled.
func (c Config) login() (user, password string, err error) {
	if !c.WindowsAuthentication() {
		return c.User, c.Password, nil
	}
	if !canLogInAsWindowsAccount {
		text := fmt.Sprintf("could not connect to the SQL Server at %s: Windows authentication needs the Windows binary, scoot.exe; this binary is for %s", c.address(), runtime.GOOS)
		return "", "", &Error{Text: text}
	}
	return "", "", nil
}

// processAccount is the account Windows reports for the process, as
// DOMAIN\user. A test stands in for it.
var processAccount = windowsAccount

// account names the Windows account a login was tried as, for an error.
func account() string {
	if name := processAccount(); name != "" {
		return "the Windows account " + name
	}
	return "the Windows account scoot runs as, whose name could not be read"
}

// Login is the login the connection is on, as the server names it: for
// Windows authentication the account, as DOMAIN\user.
func Login(ctx context.Context, q Querier) (string, error) {
	rows, err := q.Query(ctx, "SELECT SUSER_SNAME() AS login")
	if err != nil {
		return "", err
	}
	if len(rows) != 1 || len(rows[0]) != 1 || Null(rows[0][0]) {
		return "", &Error{Text: "the server did not say which login the connection is on"}
	}
	return String(rows[0][0]), nil
}
