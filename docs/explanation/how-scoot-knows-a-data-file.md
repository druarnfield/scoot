# How scoot knows a data file

For the person whose pipeline reads a folder of data files: how scoot tells a file it has loaded from a new one and from a changed one, and why it goes by the file's name and its content together.

Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

A folder gains a file a day, and each must load once. That takes a memory: scoot has to know, tomorrow, which of the files it finds are already in the target. It keeps a list of the loaded files of each target, and two things identify a file on it.

- **The name says which file it is.** It is the path under the source's root, compared exactly, case included.
- **The content says whether it changed.** It is the SHA-256 of the file's bytes.

The size and modified time that a source reports save work and decide nothing. A file whose name is on the list, with the size and time it had when it was read, is a **loaded file** and isn't opened. One whose size or time has moved is read once more, to hash it. With the same bytes it is still a loaded file. With other bytes it is a **changed file**.

## Why not something simpler

No single way of knowing a file was right in every case. [The decision record](../adr/0021-a-data-file-is-known-by-its-name-and-its-content.md) weighs four.

- **The name alone** misses a corrected file that comes under the same name.
- **The name with its size and time** loads a file twice when it is only touched or copied over itself. On a plain FTP listing every file would be, in time: the listing drops the hours and minutes as a file ages.
- **The content alone** misses a second file that happens to be identical, such as a daily snapshot on a day when nothing changed.
- **The greatest modified time so far** misses for ever a file that becomes visible late with an older time.

Name and content together get each of these right. A file copied over itself doesn't load twice. A corrected file is noticed. An identical file under a new name is a new file, and scoot loads it, under `append` with a warning that gives both names, because failing there would stop honest daily snapshots.

## What a changed file does depends on the strategy

Once scoot knows a file has changed, the right thing to do depends on what the target can take back.

Under `append` the rows of the old bytes are in the target, and an append can't take them back. So a changed file stops the pipeline before the target is touched. The exception is a file that held no rows when scoot loaded it: there's nothing to take back, so when it comes again with rows, scoot loads it as new. Under `merge` each row replaces the target's row of its key, so the changed file is read again, whole, and a corrected file corrects its rows. Under `full` every matching file is read on every run anyway.

`group_replace` needed a rule of its own. Say January comes as two files, the second a day after the first. A run that read only the second would replace January with half of itself, and nothing would say so. So group replace reads whole groups: when one file of a group is new or changed, every matching file of that group is read again. Two simpler rules were turned down. Leaving loaded files out, as `append` does, is cheap and loses the first file's rows in silence. Reading every matching file on every run is always right, and fetches years of files each night for one new one. [The decision record](../adr/0022-group-replace-reads-whole-groups-of-data-files.md) has both.

That rule is also why a value from a file's name matters so much. Scoot must know which group a file is in before it fetches the file, and only the name is known then. A column of the data, or a sheet's name, is known only after the read, so those never decide which files are read.

## A list that is never cut short

The list has no age limit and no size limit, and the retention period of the run record doesn't touch it. Every other loader that was found to keep such a list bounds it, at 14 days, 64 days or 10,000 files, and past the bound a file is missed or loaded twice: [the decision record](../adr/0021-a-data-file-is-known-by-its-name-and-its-content.md) has what was found. The cost of no bound is small: a file a day for ten years is about 3,650 rows.

A list with no end has one awkward consequence. A file that can't be read would stop its pipeline until someone moved it. So an operator can change the list by hand: `scoot files accept` records a file as loaded without loading it, which makes it an **accepted file**, and `scoot files forget` takes one off the list so that the next run reads it as new.

The list belongs to the target, as the rest of load state does, and it is written in the commit that changes the target. A run that fails leaves the list as it was, with the target.

## What it can't see

Scoot hashes a file only when its listing has moved, since hashing every file on every run would mean fetching every file on every run. So a file replaced with the same size and the same modified time, and on S3 the same ETag, isn't noticed.

And a file that is still being written looks like a whole one. A supplier's upload can stall half way. Scoot notices a file that changes while it reads it, but not one whose upload has stopped. That is what a settling time is for: with `settled_for`, a run leaves a file until nothing has written to it for that long.

## Related

- [Loaded files](../reference/loaded-files.md): which files a run reads under each strategy.
- [Loaded files by hand](../reference/loaded-files-by-hand.md): what `scoot files list`, `forget` and `accept` show and change.
- [File patterns](../reference/file-patterns.md): how files are picked, and how a settling time is written.
- [Get past a broken or changed data file](../how-to/get-past-a-broken-or-changed-data-file.md): the commands for each case.
- [Why scoot never guesses a data file](why-scoot-never-guesses-a-data-file.md): the same care, applied to what is inside a file.
