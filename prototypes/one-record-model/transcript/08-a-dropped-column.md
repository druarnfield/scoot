# A run record column that is dropped

`definition_change` looks like it duplicates the definition history, so an engine might drop it. A pipeline run made before there was a history holds:

| pipeline | definition_change |
|---|---|
| fact_sales | added column region varchar(20) |

The definition history holds 0 entries for it: history starts at the first success on the newer engine (#255).

Dropping the column loses the only record of that change, so rule 7 of #249 forbids it. The rule allows a drop only when the value is held elsewhere **for every old row**, or nothing reads it, and #254 has `status` show every column. Of today's 23 columns of `pipeline_runs`, `project` is the only one that qualifies.

**A column added to the run record is in practice permanent.** The same goes for its meaning: `groups_replaced` is specified as the groups present in the extract. With fingerprints fewer are written than are present. That needs a new column, `groups_unchanged`, and `groups_replaced` keeps the old meaning.
