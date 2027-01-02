# Coding standards

For whoever reviews a change. What a tool can check is in `make check` (`.golangci.yml`) and not here: before adding a rule, see whether a lint or a test could hold it. The words are `GLOSSARY.md`'s, and the decisions are in `docs/adr/`.

## Tests

- **A failure prints the cause.** A test that fails because a run failed prints the run's own error, and not only that the outcome or the count was wrong. Three failures that came once could not be explained because the message was gone.
- **An elapsed time may be 0.** The clock on Windows is coarse. Where a test needs a time above 0, its fake takes at least 40 ms to answer.
- **The clock starts after the set-up.** A test that holds something to a time opens DuckDB, connects and makes its fixture first: on a busy machine opening DuckDB alone has taken over seven seconds.
- **Look for a phrase, not a letter.** A message holds names, paths and addresses, so `strings.Contains(message, "b")` is nearly always true and `!strings.Contains(message, "b1")` is sometimes false by chance. Look for the words around it: `the pipeline run of b in`.
- **A promise in a guide has a test.** A sentence in `docs/` that says what scoot never or always does to what it records, such as "taken from the ordinary read, never from a range", is held by a test whose name says the same. A review that meets such a sentence, new or touched by the change, looks for the test and for the case where the usual path brings nothing: in spec #321 that case moved a watermark back, and the sentence had no test.
- **A test that says where something happens asserts that it happened there.**
- **A test asks for what it uses.** One that logs in to the test database itself takes its settings from `testdb.Target`, which makes the database. A test that needs another to have run before it fails when it runs alone.
