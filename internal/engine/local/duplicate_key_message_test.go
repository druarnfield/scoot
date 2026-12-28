package local_test

import (
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/mssql"
	"github.com/druarnfield/scoot/internal/testdb"
)

// A server's message is passed on as the server sent it, to the record too
// (ADR 0018). Two that quote a key's values are those of a unique constraint
// (2627) and a unique index (2601), which somebody else put on a target:
// scoot makes neither.
func TestSQLServersMessageOfADuplicateKeyIsRecordedAsItWasSent(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		add    string
		number int64
	}{
		"a unique constraint": {"ALTER TABLE %s ADD CONSTRAINT uq_code UNIQUE (code)", 2627},
		"a unique index":      {"CREATE UNIQUE INDEX ux_code ON %s (code)", 2601},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testdb.New(t)
			f.Exec("CREATE TABLE " + f.Table("src") + " (code nvarchar(10) NOT NULL)")
			f.Exec("INSERT INTO " + f.Table("src") + " VALUES (N'KX-7001')")
			dir := projectOf(t, f, map[string]string{"dst": appendPipeline(f, "src", "dst")})
			first, _, err := runIn(t, f, dir)
			succeeded(t, first, err)
			f.Exec(strings.Replace(c.add, "%s", f.Table("dst"), 1))
			result, _, err := runIn(t, f, dir)
			p := failedPipeline(t, result, err, engine.FailApplyFailed)
			outcome, number, message := recorded(t, f, result.RunID, "dst")
			if outcome != "failed" || number == nil || mssql.Int(number) != c.number || message != p.Error.Message || !strings.Contains(message, "The duplicate key value is (KX-7001)") {
				t.Errorf("the record holds error %v, %q\nwant %d with the key's value, as the result has it: %q", number, message, c.number, p.Error.Message)
			}
		})
	}
}
