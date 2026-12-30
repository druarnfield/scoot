# /// script
# requires-python = ">=3.11"
# dependencies = ["pyspark==4.3.0"]
# ///
"""Write the Parquet files of this folder again, with Spark.

    uv run write.py

It needs a JVM, 17 or later, and README.md says what each file is for. The
values are the ones internal/fileread/spark_parquet_test.go expects, which
has them written out again: change both.
"""
import os
import pathlib
import shutil
import tempfile

HERE = pathlib.Path(__file__).resolve().parent

# Every type that Spark's documentation names and its writer has without a
# setting: an ordinary row, the two ends of what a column holds, and NULLs. A
# timestamp is given in UTC, and the session is in another zone.
EVERYDAY = """
SELECT * FROM VALUES
  (1, true, -8Y, -16S, -32, -64L, FLOAT(1.25), 1.125D,
   CAST(1234567.89 AS DECIMAL(9,2)), CAST(12345678.1234 AS DECIMAL(18,4)), CAST('1234567890123456789012345678.0123456789' AS DECIMAL(38,10)),
   DATE '2026-03-04', TIMESTAMP '2026-03-04 05:06:07.123456Z', TIMESTAMP_NTZ '2026-03-04 05:06:07.123456',
   'héllo', X'0001', CAST(NULL AS STRING), CAST(NULL AS TIMESTAMP)),
  (2, false, CAST(-128 AS TINYINT), CAST(-32768 AS SMALLINT), CAST(-2147483648 AS INT), CAST(-9223372036854775808 AS BIGINT), FLOAT(-0.5), -1.5D,
   CAST(-9999999.99 AS DECIMAL(9,2)), CAST(-99999999999999.9999 AS DECIMAL(18,4)), CAST('-9999999999999999999999999999.9999999999' AS DECIMAL(38,10)),
   DATE '1969-12-31', TIMESTAMP '1969-12-31 23:59:59.999999Z', TIMESTAMP_NTZ '1969-12-31 23:59:59.999999',
   '', X'', NULL, NULL),
  (3, true, 127Y, 32767S, 2147483647, 9223372036854775807L, FLOAT(16777216), 9007199254740992D,
   CAST(9999999.99 AS DECIMAL(9,2)), CAST(99999999999999.9999 AS DECIMAL(18,4)), CAST('9999999999999999999999999999.9999999999' AS DECIMAL(38,10)),
   DATE '9999-12-31', TIMESTAMP '9999-12-31 23:59:59.999999Z', TIMESTAMP_NTZ '9999-12-31 23:59:59.999999',
   '日本語', X'FF', NULL, NULL),
  (4, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL)
AS t(n, flag, i8, i16, i32, i64, f32, f64, small, middle, wide, day, at, at_local, name, photo, nothing, never)
"""

# The types Spark has behind a setting in this version: TIME, and timestamps
# to the nanosecond.
BEHIND_A_SETTING = """
SELECT * FROM VALUES
  (1, CAST('05:06:07.123456' AS TIME(6)), CAST('05:06:07.123456789' AS TIME(9)),
   CAST('2026-03-04 05:06:07.123456789' AS TIMESTAMP_NTZ(9)), CAST('2026-03-04 05:06:07.123456789Z' AS TIMESTAMP_LTZ(9))),
  (2, CAST('23:59:59.999999' AS TIME(6)), CAST('23:59:59.999999999' AS TIME(9)),
   CAST('1969-12-31 23:59:59.999999999' AS TIMESTAMP_NTZ(9)), CAST('1969-12-31 23:59:59.999999999Z' AS TIMESTAMP_LTZ(9))),
  (3, NULL, NULL, NULL, NULL)
AS t(n, at_time, at_time_ns, at_ns, at_utc_ns)
"""

# What has no type of its own in the file: a column of NULL that was never
# given a type, and intervals.
NO_TYPE_OF_ITS_OWN = """
SELECT * FROM VALUES
  (1, NULL, INTERVAL '1 02:03:04.5' DAY TO SECOND, INTERVAL '2-3' YEAR TO MONTH),
  (2, NULL, NULL, NULL)
AS t(n, void, span, months)
"""

STAMPS, LEGACY = "spark.sql.parquet.outputTimestampType", "spark.sql.parquet.writeLegacyFormat"
FILES = {
    "defaults": (EVERYDAY, {}),
    "timestamp-micros": (EVERYDAY, {STAMPS: "TIMESTAMP_MICROS"}),
    "timestamp-millis": (EVERYDAY, {STAMPS: "TIMESTAMP_MILLIS"}),
    "legacy-format": (EVERYDAY, {LEGACY: "true"}),
    "behind-a-setting": (BEHIND_A_SETTING, {"spark.sql.timeType.enabled": "true", "spark.sql.timestampNanosTypes.enabled": "true"}),
    "no-type-of-its-own": (NO_TYPE_OF_ITS_OWN, {}),
}


def main():
    # Only this machine is to be spoken to, by an address and not by its name.
    os.environ.setdefault("SPARK_LOCAL_IP", "127.0.0.1")
    from pyspark.sql import SparkSession

    spark = (
        SparkSession.builder.master("local[1]")
        .config("spark.ui.enabled", "false")
        .config("spark.sql.session.timeZone", "Australia/Perth")
        .getOrCreate()
    )
    spark.sparkContext.setLogLevel("ERROR")
    with tempfile.TemporaryDirectory() as temp:
        for name, (query, settings) in FILES.items():
            for key, value in settings.items():
                spark.conf.set(key, value)
            folder = pathlib.Path(temp, name)
            # One part, in the order the rows are written above.
            spark.sql(query).coalesce(1).write.parquet(str(folder))
            for key in settings:
                spark.conf.unset(key)
            (part,) = folder.glob("part-*.parquet")
            shutil.copyfile(part, HERE / f"{name}.parquet")
            print(f"{name}.parquet, {part.stat().st_size} bytes, Spark {spark.version}")
    spark.stop()


main()
