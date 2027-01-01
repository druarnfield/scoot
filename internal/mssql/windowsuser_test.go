package mssql_test

import (
	"context"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/mssql"
)

// A user written DOMAIN\name is a Windows account and not a SQL login, though
// Authentication asks for no Windows authentication (issue #519): the driver
// sends an NTLM login in place of a user and a password. No container can take
// one, and this one's answer shows which it was sent: a SQL login that is not
// there is refused with 18456 and its name. Whole pipelines logged in so are
// the Windows job's (cmd/scoot/exe_windows_user_windows_test.go).
func TestAUserWithABackslashIsSentAsAWindowsAccount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const password = "a-made-up-Passw0rd"
	for _, authentication := range []string{"", "password"} {
		as := func(user string) mssql.Config {
			return environment(t, func(c *mssql.Config) {
				c.Authentication, c.User, c.Password = authentication, user, password
			})
		}
		_, err := mssql.Connect(ctx, as(`CORP\svc_scoot`))
		e := sqlError(t, err)
		if e.Number != 18452 || !mssql.LoginRefused(err) || !strings.Contains(e.Text, " refused the login: ") {
			t.Errorf("authentication %q: %v; want the server's 18452, its answer to a Windows account, worded as a refused login", authentication, err)
		}
		_, sourceErr := mssql.OpenSession(ctx, nil, as(`CORP\svc_scoot`))
		if sourceErr == nil || sourceErr.Error() != err.Error() {
			t.Errorf("authentication %q: a source says %v, and the environment %v", authentication, sourceErr, err)
		}
		// Neither a SQL login nor the account scoot runs as.
		for _, wrong := range []string{"SQL login", "SQL Server login", "Windows authentication", "the Windows account", password} {
			if strings.Contains(err.Error(), wrong) {
				t.Errorf("authentication %q: the message says %q: %v", authentication, wrong, err)
			}
		}

		_, err = mssql.Connect(ctx, as("svc_scoot"))
		if e := sqlError(t, err); e.Number != 18456 || !mssql.LoginRefused(err) {
			t.Errorf("authentication %q: a user with no backslash: %v; want the server's 18456, its answer to a SQL login", authentication, err)
		}
	}
}
