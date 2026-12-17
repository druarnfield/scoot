"""Create the probe tables in the Oracle `scoot_spike` schema.

EARLY_DATES  hand-picked probe values, as DATE and as TIMESTAMP(6).
EVERY_DAY    one row per day from Oracle 0001-01-01 to 1600-01-01, for the sweep.
"""

from common import connect

# (label, Oracle literal in SYYYY-MM-DD HH24:MI:SS). Oracle's own calendar is Julian
# before 1582-10-15, so 0100-02-29 is a real Oracle date and 1582-10-05..14 are not.
PROBES = [
    ("oracle minimum", "-4712-01-01 00:00:00"),
    ("1 BC last day", "-0001-12-31 00:00:00"),
    ("year 1 first day", "0001-01-01 00:00:00"),
    ("year 1 second day", "0001-01-02 00:00:00"),
    ("year 1 third day", "0001-01-03 00:00:00"),
    ("year 1 with time", "0001-01-01 13:14:15"),
    ("year 1 last day", "0001-12-31 00:00:00"),
    ("julian-only leap day", "0100-02-29 00:00:00"),
    ("day after it", "0100-03-01 00:00:00"),
    ("year 200", "0200-03-01 00:00:00"),
    ("year 300", "0300-03-01 00:00:00"),
    ("year 1000", "1000-01-01 00:00:00"),
    ("year 1500", "1500-03-01 00:00:00"),
    ("last julian day", "1582-10-04 23:59:59"),
    ("first gregorian day", "1582-10-15 00:00:00"),
    ("day after cutover", "1582-10-16 00:00:00"),
    ("before datetime minimum", "1752-12-31 00:00:00"),
    ("datetime minimum", "1753-01-01 00:00:00"),
    ("1900 first day", "1900-01-01 00:00:00"),
    ("1900 not a leap year", "1900-03-01 00:00:00"),
    ("modern", "2026-12-17 13:14:15"),
    ("maximum", "9999-12-31 23:59:59"),
]

# Dates inside the ten days the Gregorian reform skipped. Oracle has no such days;
# inserted separately to see what it does with them.
SKIPPED = ["1582-10-05 00:00:00", "1582-10-10 00:00:00", "1582-10-14 00:00:00"]


def main() -> None:
    con = connect(mssql=False)

    def ora(sql: str) -> None:
        con.execute("SELECT * FROM oracle_execute('ora', ?)", [sql]).fetchall()

    def ddl(sql: str) -> None:
        # oracle_execute takes DML only; DDL goes through the admin function.
        con.execute("SELECT * FROM oracle_execute_admin('ora', ?)", [sql]).fetchall()

    for name in ("EARLY_DATES", "EVERY_DAY"):
        ddl(f"DROP TABLE IF EXISTS {name} PURGE")
    ddl(
        """CREATE TABLE EARLY_DATES (
             ID NUMBER(4) NOT NULL, LABEL VARCHAR2(40) NOT NULL,
             D DATE, TS TIMESTAMP(6))"""
    )
    fmt = "SYYYY-MM-DD HH24:MI:SS"
    n = 0
    for label, lit in PROBES:
        n += 1
        # The timestamp carries microseconds where there is a time part to carry.
        frac = ".999999" if lit.endswith("23:59:59") else ".000000"
        ora(
            f"""INSERT INTO EARLY_DATES VALUES ({n}, '{label}',
                  TO_DATE('{lit}', '{fmt}'), TO_TIMESTAMP('{lit}{frac}', '{fmt}.FF6'))"""
        )
    for lit in SKIPPED:
        n += 1
        try:
            ora(
                f"""INSERT INTO EARLY_DATES VALUES ({n}, 'skipped day {lit[:10]}',
                      TO_DATE('{lit}', '{fmt}'), TO_TIMESTAMP('{lit}', '{fmt}'))"""
            )
            print(f"skipped day {lit[:10]}: Oracle accepted it")
        except Exception as exc:  # noqa: BLE001 - the error text is the finding
            print(f"skipped day {lit[:10]}: Oracle refused it: {str(exc).splitlines()[0]}")

    # One row per day. Adding whole numbers to a DATE walks Oracle's own calendar.
    ddl(
        """CREATE TABLE EVERY_DAY AS
           SELECT CAST(LEVEL AS NUMBER(7)) AS N, DATE '0001-01-01' + (LEVEL - 1) AS D
           FROM dual
           CONNECT BY DATE '0001-01-01' + (LEVEL - 1) <= DATE '1600-01-01'"""
    )
    print(con.execute("SELECT * FROM oracle_query('ora', 'SELECT COUNT(*) FROM EARLY_DATES')").fetchall())
    print(con.execute("SELECT * FROM oracle_query('ora', 'SELECT COUNT(*), MIN(D), MAX(D) FROM EVERY_DAY')").fetchall())


if __name__ == "__main__":
    main()
