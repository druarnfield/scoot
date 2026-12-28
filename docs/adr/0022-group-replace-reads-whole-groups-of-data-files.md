# Group replace reads whole groups of data files, and a row from a data file never replaces a newer one

ADR 0021 has `append` and `merge` leave loaded files out, and left `group_replace` open. January comes as two data files, the second a day after the first. A run that read only the second would replace January with half of itself, and nothing would say so.

**Group replace reads whole groups.** Where a grouping column comes from the file (its name, or a value read from its name such as a month), scoot knows which group each matching file belongs to before it fetches one. The file set is every matching file that shares those values with a file that is not a loaded file, or with a changed file. A `group_by` with no such column puts every matching file in one group: the run reads them all when one is new or changed, and none when nothing has moved. Grouping by the file's name is the finest case, and is how a corrected file replaces exactly its own rows.

Turned down:

- **Leaving loaded files out, as `append` does.** It is cheap, and it loses the first file's rows in silence.
- **Reading every matching file on every run.** It is always right, and it fetches years of files each night for one new one.
- **A key by which the author says that loaded files may be left out.** The rule above needs nothing declared and cannot split a group.

**A row from a data file never replaces a newer one,** where the author has said what newer is. One key in several files is ordinary: three years of monthly files hold each customer 36 times. A file merge may declare `watermark`, a column of the data or one that comes from the file, and it is only the age of a row. Loaded files already limit what is read, so it limits nothing, and no value of it is recorded in load state. Under `duplicate_keys: newest` the greatest value wins within one extract, as for any merge, and a row is left out when the target's row of that key has a greater value. A row with an equal value replaces it, so a corrected file still corrects its own rows.

Turned down:

- **The order the files are read in says which row is newest.** Nothing is declared, and a wrong order is silent. A file that arrives late, or a changed file read again, would still put old values back.
- **A second key that means age, for file pipelines only.** `duplicate_keys: newest` would then need one of two keys, by the kind of source.

## Consequences

- **A file gone from the source leaves its group when the group is read again.** Its rows stay while nothing new arrives for the group. When something does, the group becomes the files that match now, the gone file's record is removed in the same commit, and `plan` and `run` warn first with the number of such files and of rows that will not come back.
- **A group is held while a loaded file of it is still settling** (`held_while_settling`). *Added 29 December 2026, decided with the owner (#394):* Read without that file, the group would be replaced without the rows it gave. ADR 0023 has the rule.
- **A file that gives no row still names its group.** Where every grouping column comes from the file's name, a run deletes the groups of every file it reads, so a file corrected to hold only its header takes its old rows out. Where a column of the data is in `group_by` too, scoot cannot know which groups those rows are in: they stay, and `plan` and `run` warn. Added by the owner's decision, December 2026.
- **An accepted file is read when its group is read again,** because it may stand for rows the target holds. A broken one fails the pipeline run with the target untouched, as under a reread.
- **A column that comes from the file's name must be known before the file is fetched.** The sheet name and a row number are not, and do not limit what group replace reads.
- **Without `duplicate_keys: newest` the later read wins,** as for any merge: a changed file read again can put old values back over newer ones. The closing line warns when a changed file was read.
- **A tie still fails:** two files with the same date in their names and one key between them stop the run.
- **A date in a name may lie ahead.** *Added 29 December 2026, decided with the owner (#394):* A merge that keeps the newest row fails on a date more than a day ahead of scoot's clock. That check does not apply where the watermark is a name part, of the file or of the sheet: a file named for a day still to come, a forecast or a period's end, is an ordinary file, and no read starts from the value.
- **A new column does not read every matching file again.** The run adds it, leaves the rows of loaded files NULL there, and warns with `--reread` named. A reread of years of files, which also reads every accepted file, is too much for a side effect.
- **A sweep has no effect on a file pipeline,** with or without a `watermark`. No data file is left out by a watermark, and a changed file is found by its content. `--reread` reads every matching file.
- **A file pipeline takes no `chunks` and no `window`.** A data file is not a chunk, and the grouping columns that come from the file's name do a window's work.
