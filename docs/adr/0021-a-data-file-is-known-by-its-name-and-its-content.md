# A data file is known by its name and its content, and the list of loaded files is never cut short

A folder gains a file a day and each must load once. Scoot records in load state every data file a target's rows came from. The file's name, its path relative to the root, says which file it is. The SHA-256 of its bytes (ADR 0020) says whether its content is what was loaded. What the listing says (size, modified time, and the ETag on S3) only saves a fetch: a matching file whose name is recorded and whose listing has not moved is a loaded file. One whose listing has moved is fetched and hashed. The same hash means that it is still a loaded file; another makes it a changed file.

No single identity was right in every case:

- **The name alone** misses a corrected file under the same name.
- **The name and the listing** load a file twice when it is only touched or copied again. On a plain FTP listing every file would be: its time loses the hours and minutes as the file ages.
- **The content alone** misses a second file that happens to be identical, such as a daily snapshot that did not change.
- **The greatest modified time so far,** as other loaders keep it, misses for ever a file that becomes visible late with an older time.

The list has no bound. Every other loader found to keep one bounds it (14 days, 64 days, 10,000 files), and past the bound a file is missed or loaded twice. A file a day for ten years is about 3,650 rows.

## Consequences

- **A file replaced with the same size and modified time, and the same ETag on S3, is not noticed.** Only fetching every file on every run would show it.
- **`append` and `merge` leave loaded files out, with nothing to declare.** `full` reads every matching file. What `group_replace` does was not decided here, since a group split over two files would lose the rows of the first: ADR 0022 decides it.
- **A changed file stops an `append` pipeline** before its target is touched, because the old rows are still there. `merge` reads it again whole.
- **A new name with content already loaded is a new file.** It is loaded, and `append` warns with both names. Failing would stop honest daily snapshots. *Added 29 December 2026, decided with the owner (#394):* Two new files of one run with the same content are both loaded, and warned of in the same way.
- **The list belongs to load state:** a table with a row for each file, written in the commit that changes the target, never pruned, and outside the retention period. It is kept under every strategy, so that it always means the files the target's rows came from.
- **A file gone from the source changes nothing.** Its record stays, so a file put back does not load twice. A full refresh rebuilds from the files that match now, so it loses the rows of those that are gone, and warns first.
- **A target that was dropped is loaded again from every matching file.** *Added 29 December 2026, decided with the owner (#394):* The list outlives the table, and it then speaks of rows that are gone. Leaving its files out would load a target with only the newest file in it, in silence. `plan` and the run warn first, with the files that no longer match and the rows that will not come back (`loaded_files_without_target`).
- **An operator can forget a file or accept one** without loading it. With no bound and no expiry, a broken file would otherwise stop its pipeline until someone moves it.
- **After the root moves, the listing is not trusted once.** Every matching file is hashed. Files that kept their names are still loaded files; under `append`, a new name with loaded content then stops the run.
- **`plan` fetches the loaded files whose listing has moved,** since a changed file blocks an `append` pipeline.
- **The names are data in the state schema,** and a later engine must read them as this one wrote them: relative to the root, compared exactly, case included. *Added 29 December 2026, decided with the owner (#394):* A matching file whose name the list cannot hold as it is, over 450 characters, ending in a space or not valid UTF-8, fails the pipeline run before anything is read (`invalid_file_name`). Read, it would fail at the commit, or be recorded under another name and read again on every run.

## Amendment: an `append` loads a changed file that gave no rows

*Added 1 January 2027, decided with the owner (#514).*

- **An `append` loads a changed file as new, with no stop, when scoot's own record of the file shows 0 rows and `accepted: false`.** The record proves the target got nothing from it. A file an operator accepted still stops with `changed_file`, since scoot cannot know what the target holds of it.
