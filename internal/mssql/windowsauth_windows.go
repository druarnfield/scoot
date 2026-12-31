package mssql

import "os/user"

// canLogInAsWindowsAccount: the driver registers its SSPI provider on
// Windows and makes it the default (third_party/go-mssqldb/auth_windows.go).
const canLogInAsWindowsAccount = true

// windowsAccount is the account of the process, as DOMAIN\user, or empty
// when Windows does not give it.
func windowsAccount() string {
	current, err := user.Current()
	if err != nil {
		return ""
	}
	return current.Username
}
