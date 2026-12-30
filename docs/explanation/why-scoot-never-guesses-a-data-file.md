# Why scoot never guesses a data file

For the person who writes a pipeline over CSV files, Parquet files or workbooks: why you declare what looks obvious, and what scoot does where a file leaves a question open.

A data file says less than it seems to. A CSV file has a header and text. A workbook is laid out for a person to read. Even a Parquet file, which states its types, says nothing of the file that arrives tomorrow. Most loaders fill the gap with a guess: they sample some rows, pick types, and load. Scoot makes you say it instead, and where a file can be read in two ways it fails and names both.

The reason is what a wrong guess costs. A guess that is wrong doesn't fail. It loads, under the wrong type or the wrong month, and you find out from a report weeks later. A refusal costs you a line of YAML today.

## What a guess got wrong

This isn't caution for its own sake. Each rule below answers something that was seen to go wrong, without a word, when the reading was left to a guess. [The decision record](../adr/0025-csv-is-read-as-text-and-parquets-types-are-the-files.md) has the cases.

- A format reader that sniffed a CSV file's types and layout read a file with bad rows as one text column.
- A sniffed type was right for the rows sampled and wrong further down.
- Columns matched by position loaded a reordered file under the wrong names.
- Several Parquet files in one read took the first file's columns: `12345678.1234` became `12345678.12`, and an extra column vanished.

So scoot sniffs nothing. For every format the columns you list are the whole table, and each file is matched to the list by its header's names, and by position only where you declare that it has no header.

## A number is written many ways

`1,200` is one thousand two hundred in London and one point two in half of Europe. `03/04/2026` is a day in March or a day in April. Nothing in the file says which, and a sample can't tell you either: every value in it may fit both readings.

So a CSV file is read as text, and each column is converted by what you declared for it: a decimal mark, a thousands mark, the formats a date is written in. Scoot never takes such a value unasked. Where you list two date formats and a value fits both with different results, the run fails on that value, and the order of your list never decides. Where a value fits neither, the error names the key that would have made it fit, and when two keys would, it names both and leaves the choice to you.

A pipeline run converts every column of every file before it fails, so one run tells you all of it. That is the other half of not guessing: a refusal has to be worth reading.

## A workbook is laid out for a person

A sheet has a title above the sheet table, a total below it and a note beside it. A person tells them apart at a glance. A program that tried would be guessing which rows are data, so scoot takes nothing for a row of data unasked: you say which columns the header holds, which column every row of data has, and which rows to drop.

There is one place where scoot does guess, and it is kept apart on purpose. `scoot suggest` reads a workbook and drafts a pipeline file for it. The draft is a guess, it is the only one scoot makes, and a run never uses it: a run reads what the pipeline file declares. On the generated workbooks scoot is tested with, about half the drafts of a sheet table read it wrongly, which is a fair measure of how far a guess can be trusted. The draft comes with a preview so that you can check it before you keep it.

## A number is shown one fixed way

A text column that reads a cell holding a number loads the number as shown: `1,200.50` for 1200.5 under the cell's format. But Excel has no single answer for what a cell shows. The same workbook shows `12/27/2026` on one machine and `27/12/2026` on another, and a wide column shows digits that a narrow one rounds.

A pipeline run must load the same text wherever it runs. So scoot renders the number itself, one fixed way: as the format's code is written, with month names in English, whatever the machine that saved or opens the file would show. Where the format says only "the system's date", the file itself leaves the reading to the machine, and scoot fails and names the cell. For the commonest such format, a key of the pipeline says how the date is shown.

Three other answers were turned down, and each is a guess. Showing such a date as an American Excel does would load a day and month the wrong way round in half the files, with nothing said. ISO text is unambiguous, but it isn't what you see on the sheet, and a text column is declared to hold what is seen. Showing a number as a cell of default width does would load `18474075.5625` as `18474075.56`, and the width of a column isn't the value. [The decision record](../adr/0029-a-number-is-shown-one-fixed-way-and-never-by-the-viewers-settings.md) has the rest.

## A file's name is read one way or not at all

The same rule holds before a file is opened. `sales-2026-10-north.csv` fits the pattern `sales-{month}-{region}.csv` as month `2026` and as month `2026-10`. Taking the shortest match, or the longest, would be a guess that loads rows under the wrong month without a word, and under group replace it would replace the wrong group. Scoot picks neither: the pipeline run fails, and names the file.

A pattern that matches no file fails too, unless you declare `no_files: ok`. A mistyped pattern and a moved folder look the same as a quiet month, and only you know which it is. Succeeding with a warning was turned down, because a nightly run that has read nothing since the folder was renamed would stay green.

There are no regular expressions for the same reason. A regular expression says everything, and an author who meant `sales.csv` picks `salesXcsv`. [The decision record](../adr/0023-a-file-pattern-takes-wildcards-and-name-parts-and-never-guesses.md) has what else was turned down.

## What a Parquet file states, scoot takes; what it doesn't, scoot doesn't invent

A Parquet file states its columns and their types, so you needn't. That isn't a guess: the type is the file's own.

The guessing starts between files. Before any row is read, scoot compares the files of one run by column name, and a column that some files lack, or whose type differs between two of them, fails the run. Nothing is widened quietly, not even a 32-bit integer in one file and a 64-bit one in the next. And whether a file marks a column as required is ignored, because the next file may not: one writer was seen to mark a column so whenever the rows written happened to hold no NULL, so the mark changed from one night's file to the next.

## What you get for it

You write more YAML than with a loader that guesses: every column of a CSV file with its type, the marks of a number, the rows of a sheet. In return, a pipeline that loaded yesterday loads the same way today, on any machine, and a file that has changed its shape stops the run with the file, the record and the value named.

If you want to see how scoot reads a file before anything is loaded, `scoot preview` shows it, for one file, with what became of each row.

## Related

- [How a column's values are written](../reference/column-values.md): the keys that say how a number, a date or a yes or no is written.
- [CSV files](../reference/csv-files.md), [Parquet files](../reference/parquet-files.md) and [How a workbook is read](../reference/workbooks.md): what each format takes.
- [File patterns](../reference/file-patterns.md): what a pattern matches, and which names fail.
- [Drafting a pipeline for a workbook](../reference/drafting-a-workbook.md): what `scoot suggest` drafts, and what it most often gets wrong.
- [Load a workbook](../how-to/load-a-workbook.md): a draft, a preview and a run.
