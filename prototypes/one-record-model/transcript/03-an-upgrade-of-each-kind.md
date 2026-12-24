# An imagined change to each kind, carried through an upgrade

Engine 2 wrote these. Version 3 has two new formats and two new columns. The migration sends no statement for the formats, and touches no load state row.

| Kind | As stored | As engine 3 reads it |
|---|---|---|
| watermark | format 1 `{"column":"changed_at","family":"datetime","value":"2026-12-20 10:00:00.007000","source":"erp","reads":"demo.orders"}` | format 2 `{"column":"changed_at","family":"datetime","source_type":null,"value":"2026-12-20 10:00:00.007000","source":"erp","reads":"demo.orders"}` |
| newest_period | format 1 `{"column":"month","period":"month","written":"yyyymm","newest":"202612","source":"erp","reads":"demo.budget"}` | format 2 `{"column":"month","period":"month","year_starts":1,"written":"yyyymm","newest":"202612","source":"erp","reads":"demo.budget"}` |

`source_type` is NULL because no old record can supply it. If engine 3 compared it with the source's type, every watermark would look changed and every `append` would stop. **So a run compares only what the record holds, and records what it now knows.** `year_starts` is different: format 1 could only mean January, so the conversion fills it in.

## Records that cannot be read, behind the gate

| What is wrong | What the engine says |
|---|---|
| a kind nobody knows | the load state "bookmark" of dw.demo.bad0 is damaged: this engine knows no such kind, and the schema version says it should |
| a format newer than the engine | the load state "watermark" of dw.demo.bad1 is damaged: it is in format 9, and this engine knows 1 to 2 |
| not JSON | the load state "watermark" of dw.demo.bad2 is damaged: unexpected EOF |
| a field its format does not have | the load state "watermark" of dw.demo.bad3 is damaged: json: unknown field "zone" |

The last one is a developer who added a field and forgot the new format number. Decoding strictly makes that an error; Go's default would drop the field and write the record back without it.
