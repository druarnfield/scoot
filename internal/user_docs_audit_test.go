package internal_test

// What four audits of release 0.3.1 found the documents saying that scoot
// does not do, or that no run had shown, and the owner's rulings on them of
// 31 December 2026: the env file in the image, Windows authentication, the
// starter project, the spec and the ADRs. A figure or a word that another
// file of the repo holds is read from there.

import (
	"regexp"
	"strings"
	"testing"
)

const (
	projectFilePage  = "docs/reference/project-file.md"
	doctorChecksPage = "docs/reference/doctor-checks.md"
	stepOneSpec      = "docs/specs/step-1-engine-cli.md"
	windowsLoginPage = "docs/how-to/" + windowsAuthenticationPage
)

// The image sets SSL_CERT_FILE itself, and a variable that is set wins over
// the env file, so the page says that the file cannot give it there.
func TestThePageOfVariablesSaysWhichVariableTheImageSetsItself(t *testing.T) {
	image := readDoc(t, "Dockerfile")
	const page = "The image sets `SSL_CERT_FILE` itself"
	if !strings.Contains(image, "\nENV SSL_CERT_FILE=") {
		t.Fatalf("the image no longer sets SSL_CERT_FILE: %s says %q", variablesPage, page)
	}
	pageHas(t, variablesPage, "## The env file", page, "has no effect", "`docker run`")
}

// The image runs as a user of its own, so a scoot.env readable by its owner
// alone stops it, and the page does not advise one without saying so.
func TestThePageOfVariablesDoesNotAdviseAnEnvFileTheImageCannotRead(t *testing.T) {
	pageHas(t, variablesPage, "## The env file", "for what they lack", "runs as user 65532", "stops at a `scoot.env` it cannot read")
	pageLacks(t, variablesPage, "and readable by you alone.\n")
}

// A test holds the format's rules and none compares them with Docker's
// reader, so the page claims the one difference that is known.
func TestThePageOfVariablesClaimsNoMoreOfDockersFormatThanIsHeld(t *testing.T) {
	pageLacks(t, variablesPage, "The format is that of Docker's")
	pageHas(t, variablesPage, "## The env file", "One difference is known", "have not been compared")
}

func TestTheAirflowPageHasNoEnvFileMounted(t *testing.T) {
	pageHas(t, airflowPage, "### Connections and passwords", "Mount no `scoot.env`", "set to nothing", "](../reference/variables.md#the-env-file)")
}

// The env file is a developer's own (the glossary), so the guide gives none
// to an operator on a server, and it says what the image reads beside the
// one Docker is given.
func TestTheInstallGuideKeepsTheEnvFileToTheDevelopersMachine(t *testing.T) {
	pageLacks(t, installPage, "--env-file /etc/scoot/prod.env --project-dir", "`:ro` stays for every command.")
	pageHas(t, installPage, "## Keep your variables in one file on your own machine", "keep your variables in one of the two")
	pageHas(t, installPage, "## Start a project", "If you use the image", "](#keep-your-variables-in-one-file-on-your-own-machine)")
	pageHas(t, installPage, "## Give the image the other pages' commands", "`:ro` stays for every command but `init`", "](#start-a-project)")
}

// SQL Server answers a database that is not there after it took the login
// (error 4063, both Windows runs), so the message is not of a refused login.
func TestTheWindowsLoginPageHasAClosedDatabaseUnderTheMessageItGives(t *testing.T) {
	found := false
	for _, line := range strings.Split(docSection(t, windowsLoginPage, "## When the login fails"), "\n") {
		if !strings.HasPrefix(line, "| ") {
			continue
		}
		cells := cellsOf(line)
		if strings.Contains(cells[0], "refused the login") && strings.Contains(line, "database") {
			t.Errorf("%s: the row %q has the database under a refused login", windowsLoginPage, line)
		}
		if strings.Contains(cells[0], "`Cannot open database`") {
			found = true
			if !strings.Contains(cells[0], "could not connect to the SQL Server at … as the Windows account") {
				t.Errorf("%s: the row %q does not give the message's start", windowsLoginPage, line)
			}
		}
	}
	if !found {
		t.Errorf("%s has no row for `Cannot open database`", windowsLoginPage)
	}
}

// Scoot does log in as a Windows account named with its password, and
// nothing tests it (the owner's ruling, issue #519).
func TestAWindowsAccountNamedWithItsPasswordIsSaidToBeUntested(t *testing.T) {
	pageLacks(t, windowsLoginPage, "named with its password, isn't offered")
	pageLacks(t, projectFilePage, "a Windows account named with its password, and Kerberos from Linux are not offered")
	for _, page := range []string{windowsLoginPage, projectFilePage} {
		pageHas(t, page, "", "https://github.com/druarnfield/scoot/issues/519")
	}
}

// doctor reports an unset authentication variable and goes on, leaves out
// the two variables that are not needed, and warns of a short password all
// the same.
func TestThePagesSayWhatDoctorDoesUnderAnAuthenticationVariable(t *testing.T) {
	pageLacks(t, projectFilePage, "stops every command that connects with `missing_env_var`")
	pageHas(t, projectFilePage, "## How scoot logs in", "but `doctor`, which reports it as a failed `env_var_set`", "`short_password`")
	pageLacks(t, doctorChecksPage, "the memory limit, every referenced variable,")
	pageHas(t, doctorChecksPage, "", "`env_var_set` leaves out")
}

// The Windows job is skipped for a change to documents alone.
func TestNoPageSaysTheWindowsJobRunsForEveryChange(t *testing.T) {
	workflow := readDoc(t, ".github/workflows/pull-request.yml")
	_, windows, _ := strings.Cut(workflow, "\n  windows:\n")
	if windows, _, _ = strings.Cut(windows, "\n    steps:"); !strings.Contains(windows, "needs.changed.outputs.full == 'true'") {
		t.Fatal("the Windows job is no longer skipped for a change to documents alone: the pages say that it is")
	}
	for _, page := range []string{whatIsTestedPage, releasePage} {
		for n, line := range strings.Split(readDoc(t, page), "\n") {
			if strings.Contains(strings.ToLower(line), "for every change") && !strings.Contains(line, "but one to documents alone") {
				t.Errorf("%s:%d says that the Windows job runs for every change", page, n+1)
			}
		}
	}
}

// What the audits found that no run had shown.
func TestWhatIsTestedSaysWhatNoRunHasShown(t *testing.T) {
	pageLacks(t, whatIsTestedPage, "the login is NTLM")
	pageHas(t, whatIsTestedPage, "## Windows authentication", "`CREATE LOGIN … FROM WINDOWS`", "a login that a server refuses", "one with a password login has not")
	pageHas(t, whatIsTestedPage, "## The how-to pages", "CI has the image read a `scoot.env`", "`SSL_CERT_FILE` in that file")
	pageHas(t, "docs/maintainers/testing.md", "## The Windows job", "that branch has never run")
}

// versionHeld is a place that a release sets the version in: a project's
// engine key, an image tag, a link to the files of a release, or doctor's
// line.
func versionHeld(version string) *regexp.Regexp {
	v := regexp.QuoteMeta(version)
	return regexp.MustCompile(`(?m)^engine: ` + v + `\b|druarnfield/scoot:` + v + `\b|/blob/v` + v + `/|engine ` + v + `, DuckDB`)
}

// The release page names every page that holds the version, so that a cut
// leaves none behind.
func TestTheReleasePageNamesEveryPageThatHoldsTheVersion(t *testing.T) {
	version := regexp.MustCompile(`(?m)^engine: (\S+)$`).FindStringSubmatch(readDoc(t, tutorialProject+"/scoot_project.yaml"))
	if version == nil {
		t.Fatalf("%s/scoot_project.yaml has no engine key", tutorialProject)
	}
	section, held := docSection(t, releasePage, "## The version"), 0
	for _, page := range modePages(t) {
		if !versionHeld(version[1]).MatchString(readDoc(t, page)) {
			continue
		}
		held++
		if link := "](../" + strings.TrimPrefix(page, "docs/") + ")"; !strings.Contains(section, link) {
			t.Errorf("%s holds the version %s, and %s, \"The version\", does not link it", page, version[1], releasePage)
		}
	}
	if held < 8 {
		t.Errorf("%d pages found that hold the version %s: the test does not read them", held, version[1])
	}
	pageHas(t, releasePage, "## The version", "the first release that has `init`")
}

// The two ADRs carry the owner's amendments, dated, and the ADRs' own text
// stays.
func TestTheADRsCarryTheRulingsOnTheEnvFileAndInit(t *testing.T) {
	for page, wants := range map[string][]string{
		"docs/adr/0006-environments-are-kept-apart-by-credentials.md": {
			"so no file can replace what Airflow sets", "The file is never read silently.",
			"## Amendment: a variable set to nothing, and the log's level\n\n*Added 31 December 2026", "a variable set to a value", "at `info`",
		},
		"docs/adr/0007-engine-result-types-are-the-json-contract.md": {
			"with one operation per command", "## Amendment: `scoot init` calls no operation\n\n*Added 31 December 2026",
		},
	} {
		pageHas(t, page, "", wants...)
	}
}

// The step 1 spec marks each statement that release 0.3.1 replaced, on its
// own line.
func TestTheStepOneSpecMarksWhatReplacedItsStatements(t *testing.T) {
	lines := strings.Split(readDoc(t, stepOneSpec), "\n")
	for statement, ticket := range map[string]string{
		"- SQL logins only. No Windows authentication or Kerberos.": "#506",
		"- `sqlserver`: `host`, `port`, `database`, `user`":         "#506",
		"There are no secret files and no `${VAR}` interpolation.":  "#507",
		"- `plan` and `run` require the variables of the chosen":    "#506",
		"| `env_var_set` | The variable's name |":                   "#506",
		"`--format json` on `plan`, `status`, `doctor`":             "#518",
		"The full run id is in the first and closing lines only.":   "#507",
		"- Any command that writes project files":                   "#518",
		"- Windows authentication *(":                               "#506",
	} {
		found := false
		for n, line := range lines {
			if !strings.Contains(line, statement) {
				continue
			}
			found = true
			_, after, _ := strings.Cut(line, statement)
			if low := strings.ToLower(after); !strings.Contains(after, ticket) || !strings.Contains(low, "superseded") && !strings.Contains(low, "added by") {
				t.Errorf("%s:%d: %q is not marked with what replaced it, %s", stepOneSpec, n+1, statement, ticket)
			}
		}
		if !found {
			t.Errorf("%s no longer has the statement %q, which a note marks and does not remove", stepOneSpec, statement)
		}
	}
}

// A login that Windows itself could not make reaches the reader with the
// driver's words, which are read from the changed driver.
func TestTheWindowsLoginPageHasALoginWindowsCouldNotMake(t *testing.T) {
	driver := readDoc(t, "third_party/go-mssqldb/integratedauth/winsspi/winsspi.go")
	table := docSection(t, windowsLoginPage, "## When the login fails")
	for _, words := range []string{"InitializeSecurityContext failed", "AcquireCredentialsHandle failed"} {
		if !strings.Contains(driver, words+" %x") {
			t.Fatalf("the driver no longer says %q", words)
		}
		if !strings.Contains(table, "`"+words+"`") {
			t.Errorf("%s has no row for %q", windowsLoginPage, words)
		}
	}
	pageHas(t, "docs/reference/environment-connections.md", "", "a login that Windows itself could not make")
}

// init adds a line that git would not heed as it stands.
func TestTheInitPageSaysWhichLineOfAGitignoreCountsAsLacking(t *testing.T) {
	pageHas(t, initPage, "## What it writes", "a later line that starts with `!`")
}
