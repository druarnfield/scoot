package internal_test

// What the pages say of a Windows account given as `user` and `password`
// (issue #519): that a backslash makes it one, how it logs in, and what of it
// is tested. It is not Windows authentication, which is the account scoot
// runs as.

import (
	"strings"
	"testing"
)

const environmentConnectionsPage = "docs/reference/environment-connections.md"

func TestThePagesSayWhatAUserWithABackslashIs(t *testing.T) {
	// The driver decides by the backslash, on both platforms.
	for _, provider := range []string{"ntlm/ntlm.go", "winsspi/winsspi.go"} {
		if !strings.Contains(readDoc(t, "third_party/go-mssqldb/integratedauth/"+provider), `strings.ContainsRune(config.User, '\\')`) {
			t.Fatalf("%s no longer takes a user for a Windows account by its backslash, as the pages say", provider)
		}
	}
	pageHas(t, projectFilePage, "## How scoot logs in", "**A `user` with a backslash, `DOMAIN\\name`, is a Windows account,**", "NTLM", "`name@domain` is a SQL login")
	pageHas(t, environmentConnectionsPage, "", "A `user` with a backslash, `DOMAIN\\name`, is a Windows account", "NTLM switched off")
	pageHas(t, "docs/reference/sqlserver-source.md", "## The connection", "`DOMAIN\\name`", "NTLM", "](project-file.md#how-scoot-logs-in)")
	pageHas(t, windowsLoginPage, "## Use a Windows account from Linux", "`DOMAIN\\name`", "NTLM", "WAREHOUSE_USER='CORP\\svc_scoot'", "](../reference/what-is-tested.md#windows-authentication)")
	for _, page := range []string{projectFilePage, environmentConnectionsPage, "docs/reference/sqlserver-source.md", windowsLoginPage, whatIsTestedPage} {
		pageLacks(t, page, "is not offered, and", "https://github.com/druarnfield/scoot/issues/519",
			"named with its password, isn't offered", "a Windows account named with its password, and Kerberos from Linux are not offered")
	}
}

// The Linux binary has logged in so nowhere, though a server took the login it
// sends, and a real domain was never there to try.
func TestWhatIsTestedSaysWhichWindowsAccountsWithAPasswordWereTried(t *testing.T) {
	const heading = "### A Windows account given with its password"
	pageHas(t, whatIsTestedPage, heading, "Not tested: NTLM from Linux", "a domain account", "NTLM switched off")
	pageHas(t, "docs/maintainers/testing.md", "## The Windows job", "`cmd/scoot/exe_windows_user_windows_test.go`")
	setup := readDoc(t, "scripts/windows-runner/setup.ps1")
	for _, account := range []string{"scootloader", "scootstranger"} {
		if !strings.Contains(setup, account) {
			t.Errorf("the Windows job's setup no longer adds %s", account)
		}
		pageHas(t, "docs/maintainers/testing.md", "## The Windows job", "`"+account+"`")
	}
}

// A server that could not check a Windows account says that its domain is not
// trusted, whatever the reason, so no page takes 18452 for one reason alone.
func TestThePagesGiveEachReasonForALoginTheServerCouldNotCheck(t *testing.T) {
	reasons := []string{"a wrong password", "NTLM switched off"}
	pageHas(t, environmentConnectionsPage, "", "for errors 18456 and 18452", "**Error 18452**", "an account the server's domain does not know")
	pageHas(t, environmentConnectionsPage, "", reasons...)
	pageHas(t, windowsLoginPage, "## Use a Windows account from Linux", reasons...)
	pageHas(t, windowsLoginPage, "## When the login fails", "| `refused the login of the Windows account`, with `untrusted domain` |")
	pageHas(t, "docs/reference/operating-a-sqlserver-source.md", "", "error 18456 or 18452", "](environment-connections.md)")
}
