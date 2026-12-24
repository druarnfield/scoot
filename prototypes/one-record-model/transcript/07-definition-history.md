# Definition history when a new engine describes a column in more detail

Engine 2 writes format 1: a name and a type. Engine 3 writes `datetime2` where engine 2 wrote `datetime2(7)`, and format 2 adds the collation. Three runs: engine 2; engine 3 with nothing changed; engine 3 after the source's collation really changed.

| How an entry is decided | After run 2 (nothing changed) | After run 3 (collation changed) |
|---|---|---|
| Compare the text | a change is shown | a change is shown |
| Compare what the old entry holds; if that is equal, write nothing | nothing | nothing |
| Compare what the old entry holds; if that is equal but the format is newer, write an entry marked as no change | an entry, not shown as a change | a change is shown |

The first shows a change on every target after an upgrade, which #249 forbids. The second keeps #249 and then **misses a real change**: the old entry never learns the collation, so nothing is ever compared with it. The third is right in both columns, at the cost of one entry per target per format. This table is computed from the rules in the test, not run through a pipeline.

The change from `datetime2(7)` to `datetime2` needs the other half: the converter from format 1 to 2 has to rewrite the old spelling, so an engine that changes how it writes a type always needs a new format, even with no new field.
