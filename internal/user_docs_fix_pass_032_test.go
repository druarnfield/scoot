package internal_test

// What the fix pass of release 0.3.2 added to the documents: two clauses of
// the page of a file source's operation (#456, #451), and four amendments the
// owner approved on 1 January 2027 (#514, #519).

import (
	"strings"
	"testing"
)

const operatingFileSourcesPage = "docs/reference/operating-file-sources.md"

// Three attempts short of the size an ftp server gave end with a message of
// their own, which names both causes, and not with that of a file that
// changed while it was fetched.
func TestTheFileSourcesPageSaysHowAFileShortOfItsSIZEEnds(t *testing.T) {
	const words = "it was cut short on the way, or the file shrank meanwhile"
	if !strings.Contains(readDoc(t, "internal/ftpsource/ftpsource.go"), words) {
		t.Fatalf("ftpsource no longer says %q", words)
	}
	pageHas(t, operatingFileSourcesPage, "", "fetched up to three times, and the failure then does not say `changed while it was fetched`", words)
}

// The attempts at a listing are not shared between the pipelines of a source.
func TestTheFileSourcesPageSaysTheAttemptsAtAListingAreEachPipelines(t *testing.T) {
	pageHas(t, operatingFileSourcesPage, "", "three minutes on a server that says nothing, are for each pipeline that reads the source")
}

// A loaded file with no rows is read as new by an append, a user with a
// backslash has a name, and 18452 is a refused login.
func TestTheRulesSayWhatTheOwnerAmendedForRelease032(t *testing.T) {
	pageHas(t, "GLOSSARY.md", "",
		"An append also reads one as new when it comes with other content and scoot's record says that a run loaded it with no rows.\n_Avoid_: Processed file",
		"**Windows account login**:\nLogging in to a SQL Server as a Windows account that the file names, with its password: a `user` written `DOMAIN\\name`. Not **Windows authentication**, which is the account scoot runs as and takes no password.\n")
	const adr = "docs/adr/0018-scoot-recognises-a-drivers-error-by-its-code-and-words-it-itself.md"
	pageHas(t, adr, "",
		"SQL Server: 18456. A code missing from the list",
		"*Added 1 January 2027, decided with the owner (#519).*\n\n- **SQL Server's list is 18456 and 18452.** 18452 is its answer to a Windows account it could not check, a wrong password among the reasons.")
	pageHas(t, stepOneSpec, "", "- SQL logins only. No Windows authentication or Kerberos. *(Superseded in part: the Windows binary has Windows authentication, #506, ADR 0028, and a `user` with a backslash is a Windows account given with its password, which scoot logs in as over NTLM from Linux and through Windows on Windows, #519. Kerberos from Linux is still not offered.)*\n")
}

// A database of another collation comes from the harness, which asks again on
// error 1807 and drops it (#512).
func TestTheTestingPageGivesADatabaseOfAnotherCollationToTheHarness(t *testing.T) {
	const page = "docs/maintainers/testing.md"
	pageHas(t, page, "## Each test binary has a database of its own", "for the binary's own database, for `testdb.NewDatabase` and for `f.CollatedDatabase`")
	pageHas(t, page, "## Writing an integration test", "`f.CollatedDatabase(collation)` makes it, and drops it when the test ends")
	pageLacks(t, page, "one with another collation, say")
}
