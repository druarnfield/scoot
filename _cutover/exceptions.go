package cutover

// change is the change of #209 this check is of. Every change that must pass
// the harness writes its own name here: the pull request job runs for a
// change that touches this directory.
const change = "change 7, the control half: the control transaction, target metadata and the load table's DDL on go-mssqldb"

// The allowed differences of the spec (#209, section 1), each on the one
// pipeline of the fixed set that shows it. There are no others. A cutover
// changes the state of its own here, and edits nothing else in the set: no
// expected definition or value.
//
// oracle_scanner 0.9.1 came after the spec was written and closed two of its
// differences before their cutover. The twelve Julian-only leap days in a
// local time zone column a query selects as it is are refused already, so
// they are plain refusals of the set, with no entry here. And an early
// TIMESTAMP WITH TIME ZONE already lands as Oracle prints it: its entry is
// landed from the start, which holds both sides to those very rows.
//
// The SQL Server read (change 6) had no allowed difference, and neither has
// the control half of the SQL Server target (change 7, #232): no exception
// is in force for it. The load still goes through the mssql extension, so
// the bulk error's number stays pending until the load cutover (#224). The
// two of the Oracle read are landed.
var (
	loads      = ended{Outcome: "succeeded"}
	loadFailed = ended{Outcome: "failed", Code: "load_failed"}
	readFailed = ended{Outcome: "failed", Code: "extract_failed"}

	// Allowed difference 1, change 7: a bulk error has its server's number.
	loadErrorNumber = exception{
		name: "sql_error_number is filled for a bulk error", state: pending,
		was: loadFailed, becomes: loadFailed, numbered: true,
	}

	// Allowed difference 2, change 4: a query's TIMESTAMP(7-9) selected as
	// it is loads, cut to microseconds, where a value outside 1677-2262
	// failed the read ...
	timestamp9 = exception{
		name: "a TIMESTAMP(9) outside 1677-2262 loads from a query", state: landed,
		was: readFailed, becomes: loads,
		columns: "ID bigint NULL, T9 datetime2(6) NULL",
		rows:    "(1, '1500-03-01 00:00:00.123456'), (2, '9999-12-31 23:59:59.999999')",
	}
	// ... and where a local time zone column failed whatever its value.
	localTimestamp9 = exception{
		name: "a TIMESTAMP(9) WITH LOCAL TIME ZONE loads from a query", state: landed,
		was: readFailed, becomes: loads,
		columns: "ID bigint NULL, TL9 datetimeoffset(6) NULL",
		rows:    "(1, '2024-03-05 07:34:56.123456 +00:00')",
	}

	// Allowed difference 3: a query's TIMESTAMP WITH TIME ZONE around or
	// before 1582-10-15, at an offset, lands as Oracle prints it.
	earlyZoned = exception{
		name: "an early TIMESTAMP WITH TIME ZONE lands as Oracle prints it", state: landed,
		was: loads, becomes: loads,
		columns: "ID bigint NULL, TZ nvarchar(4000) NULL",
		rows: "(1, N'1582-10-15 00:30:00+01:00'), (2, N'1500-03-01 00:30:00+01:00')," +
			" (3, N'1582-10-04 23:30:00-01:00'), (4, N'1500-06-01 12:00:00+05:00')",
	}
)
