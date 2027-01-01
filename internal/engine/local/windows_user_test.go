package local_test

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/engine/local"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A Windows account the source's server could not check is a refused login
// too (error 18452, issue #519), and is asked once in a run: with a wrong
// password each more is a bad login that a domain may lock the account for.
// The server does not log whose login it was, so the connections are counted.
func TestASQLServerSourceThatCannotCheckAWindowsAccountIsAskedOnceInARun(t *testing.T) {
	t.Parallel()
	f := testdb.New(t)
	server := testdb.Target(t)
	relay := testdb.NewRelay(t, server.Host+":"+strconv.Itoa(server.Port))
	vars := f.Env()
	vars["SRC_PORT"], vars["SRC_USER"], vars["SRC_PASSWORD"] = strconv.Itoa(relay.Port()), `CORP\svc_scoot`, "not-the-password-9431"
	source := "type: sqlserver\nhost: 127.0.0.1\nport: {env: SRC_PORT}\ndatabase: " + testdb.Database() +
		"\nuser: {env: SRC_USER}\npassword: {env: SRC_PASSWORD}\ntrust_server_certificate: true\n"
	files := map[string]string{"scoot_project.yaml": f.ProjectFile(), "sources/src.yaml": source}
	for _, name := range []string{"a", "b"} {
		files["pipelines/"+name+".yaml"] = fullPipeline(f, "src", name)
	}
	result, err := local.New(engine.Options{LookupEnv: env(vars)}).Run(context.Background(), engine.RunRequest{ProjectDir: writeProject(t, files)})
	if err != nil {
		t.Fatal(err)
	}
	if result.Counts != (engine.RunCounts{Failed: 2}) {
		t.Fatalf("counts %+v, want two failed", result.Counts)
	}
	for _, p := range result.Pipelines {
		if p.Error == nil || p.Error.Code != engine.BlockSourceUnreachable {
			t.Fatalf("%s: error %+v, want %s", p.Pipeline, p.Error, engine.BlockSourceUnreachable)
		}
		if !strings.Contains(p.Error.Message, "refused the login: ") || !strings.Contains(p.Error.Message, "(SQL Server error 18452, state ") {
			t.Errorf("%s: the message does not say the server refused the login, with its number: %s", p.Pipeline, p.Error.Message)
		}
		if p.Error.Message != result.Pipelines[0].Error.Message {
			t.Errorf("%s failed with %q, and the pipeline before it with %q", p.Pipeline, p.Error.Message, result.Pipelines[0].Error.Message)
		}
	}
	if logins, _ := relay.Counts(); logins != 1 {
		t.Errorf("the run connected to the source %d times, want 1", logins)
	}
}
