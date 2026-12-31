//go:build !windows

package mssql

// canLogInAsWindowsAccount: off Windows the driver has no SSPI provider, and
// scoot offers no Kerberos (ADR 0028, amendment of 30 December 2026).
const canLogInAsWindowsAccount = false

// windowsAccount is never asked off Windows: the login is refused first.
func windowsAccount() string { return "" }
