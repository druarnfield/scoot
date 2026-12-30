# User documentation spec: pages a newcomer can learn scoot from

Settled with the owner on 29 December 2026. It is a spec of documents and of the tests that hold them, and changes nothing a run does. Words in the glossary (`GLOSSARY.md`) are used as defined there.

**This spec follows file sources.** It was written against the guides and the docs tests as they stood on `feat/file-sources` at `00dd55f`. That work is on `main` since pull requests #460, #461, #462 and #467, which changed three sentences of the guides after `00dd55f` and no heading. Its tickets are cut from `main`, and it is built before the release that brings file sources.

The pages follow Diátaxis: each page is one of tutorial, how-to guide, reference or explanation, and never mixes them.

## Problem Statement

Somebody who has never seen scoot cannot learn it from its documents. There are two guides, one for the person who writes a project's files (1,588 lines) and one for the person who runs scoot on a server (740 lines). Both are accurate, and both are a wall of text:

- **Nothing takes a newcomer through a first load.** There is no tutorial and no example project.
- **Each guide mixes four kinds of text.** Tables of keys, the reasons behind a rule, the steps of a repair and the walk through a command stand in one section, so a reader with a task reads rules, and a reader after a rule reads steps.
- **A reader with a code in hand has no page to look it up on.** The codes are named where they come up, in paragraphs.
- **There is no reference of the commands and their flags.** A flag is stated in prose where it is first needed.
- **Nothing proves an example.** The guides hold 30 YAML examples, and no test puts one through `scoot validate`.
- **The README sends a reader to a document that no longer describes scoot.** The foundations document has strayed far from what was built.

## Solution

The two guides are replaced by short pages in four folders, with an index that sends each reader to the right one.

- **A tutorial** takes a newcomer from nothing to a CSV file loaded into a SQL Server in a container, and to a second run that loads nothing.
- **How-to guides,** one goal a page, get an author or an operator with real servers to that goal.
- **Reference pages,** one subject a page with its table first, are the present text moved and split. Two are new: every command with every flag, and every code with what it means and the way out.
- **Explanation pages** hold the reasons that are now buried in the reference.

The examples of the tutorial and the how-to guides use one well-known dataset, Microsoft's Adventure Works. Tests hold the pages to scoot: every example validates, every code, flag and key has its entry, and the tutorial is run against a real SQL Server.

## User Stories

1. As a newcomer, I want one page that takes me from an empty folder to rows in a table, so that I know scoot works before I read anything else.
2. As a newcomer, I want the tutorial to need Docker and Git, so that I can follow it without asking for a server.
3. As a newcomer, I want the tutorial's data file to be in the repo, so that no step is a download that can fail.
4. As a newcomer, I want each step of the tutorial to show what I should see, so that I know at once when I have gone wrong.
5. As a newcomer, I want the tutorial to end with a second run that loads nothing, so that I see that a loaded file is not loaded twice.
6. As a newcomer, I want the README to say what scoot is in one paragraph and send me to the tutorial, so that I do not start in a reference page.
7. As a newcomer, I want an index of the docs by what I am trying to do, so that I find the page without knowing its name.
8. As a newcomer, I want every word of scoot's own explained in the glossary and used the same way on every page, so that I learn each once.
9. As an author, I want a page for each file kind with its keys in a table at the top, so that I can look a key up without reading prose.
10. As an author, I want every key that the schemas allow to be on its reference page, so that the page is the whole list.
11. As an author, I want a page for each source kind, so that I read about Oracle without reading about S3.
12. As an author, I want a page for each format of data file, so that the rules of a workbook are not between the rules of CSV and Parquet.
13. As an author, I want the type mappings of each source on a page of their own, so that I can check what a column lands as.
14. As an author, I want every example on a page to pass `scoot validate`, so that what I copy works.
15. As an author, I want a how-to page for loading a folder of CSV files once each, so that I can set up the commonest file pipeline in minutes.
16. As an author, I want a how-to page for a workbook that goes through `suggest`, `preview` and a run, so that I declare a messy sheet without guessing.
17. As an author, I want a how-to page for an encrypted workbook, so that I pass its password without writing it in a file.
18. As an author, I want a how-to page for reading data files from SFTP, FTP or S3, so that I know which keys a remote source needs.
19. As an author, I want a how-to page for a merge past a watermark, so that I load only changed rows.
20. As an author, I want a how-to page for reading an SSAS model in chunks, so that a large statement does not time out.
21. As an author, I want a page that explains when merge, sweep, reread and a full refresh are each worth it, with the measured figures, so that I choose a strategy on evidence.
22. As an author, I want a page that explains what a watermark loses in silence, so that I know the risk before I declare one.
23. As an author, I want a page that explains why scoot never guesses a data file, so that I understand why I must declare what looks obvious.
24. As an author, I want the how-to examples to read real tables of a dataset I may know, so that the example means something.
25. As an operator, I want a how-to page for installing scoot as an image or a binary, so that a server without access to the registry is covered.
26. As an operator, I want a how-to page for a SQL Server whose certificate is refused, so that I find the key for my case by the message I got.
27. As an operator, I want a how-to page for Oracle over TCPS, so that I supply a CA the right way.
28. As an operator, I want a how-to page for recovering from a failed or interrupted run, so that I know what to check before I run again.
29. As an operator, I want a how-to page for the rows a merge missed, so that I pick between a wider overlap, a sweep and a reread.
30. As an operator, I want a how-to page for a broken or changed data file, so that one bad file does not stop a pipeline for ever.
31. As an operator, I want a how-to page for finding why a pipeline began to fail, so that I look at the declaration or the source first, as the record says.
32. As an operator, I want a how-to page for a collation changed by hand, so that I have the statement that puts it right.
33. As an operator, I want a how-to page for upgrading scoot, so that I do not upgrade under a run.
34. As an operator, I want a how-to page for calling scoot from Airflow, so that retries and run keys are set up correctly.
35. As an operator, I want each how-to page to open with what I need to have, so that I know before I start whether I can follow it.
36. As an operator, I want every host in a how-to page to be a variable, so that I put my own servers in without editing the steps.
37. As an operator with a code from a log, I want one page that has every code, so that one search finds what it means and what to do.
38. As an operator, I want a page for each command with every flag, its exit codes and its JSON document, so that I can call it from a script.
39. As an operator, I want one page that says what is tested and what is not, so that I know what I may rely on.
40. As an operator, I want the warning that Amazon's S3 itself is untested to stay beside the example it concerns, so that I cannot miss it.
41. As an operator, I want a page of the variables scoot reads, so that I can set memory and temp space on a shared server.
42. As an operator, I want a page that explains how a run works, its four stages and what scoot records, so that the outcomes in `status` make sense.
43. As an operator, I want a page that explains how scoot knows a data file by its name and its content, so that I understand a changed file and an accepted file.
44. As a reader of any page, I want no page to be longer than I can read in one sitting, so that I can tell where a subject ends.
45. As a reader of any page, I want each bullet to state one rule, so that I do not miss the third rule of a paragraph.
46. As a reader who followed an old link, I want the README and the specs to point at pages that exist, so that I am not sent to a deleted guide.
47. As the owner, I want every sentence I ruled must stay to be on a page still, so that a reshape loses none of my rulings.
48. As the owner, I want a pin to be retired only by name in this spec, so that none goes quietly.
49. As the owner, I want the move of the present text to be one change with no new claim, so that I can review it as a move.
50. As the owner, I want every new claim to be run against scoot before it is written, so that the new pages are as true as the old.
51. As the owner, I want the server how-to pages proved on servers that are not the dev machine, so that they hold for a reader whose source is across a network.
52. As the owner, I want a reader who knows nothing of the repo to complete the tutorial and some how-to pages from the docs alone, so that I know the docs work for the reader they are for.
53. As a maintainer, I want a test to fail when I add a flag, a code or a key and no page has it, so that the reference cannot fall behind the code.
54. As a maintainer, I want a test to fail when a change breaks the tutorial, so that I find out before a newcomer does.
55. As a maintainer, I want the release procedure to say which pages are run again by hand, so that a how-to page that became untrue is found at a release.
56. As a maintainer, I want the maintainers' documents, the ADRs and the specs left where they are, so that this work does not move what I use.

## Implementation Decisions

### 1. Readers and scope

- **The reader the work is judged by is a newcomer:** competent in SQL and YAML, new to scoot, who must get a first pipeline loading without asking anyone. An author and an operator at work are served by how-to and reference.
- **"Author" and "operator" are ordinary words,** explained in the docs index. They get no entry in the glossary, which fixes the words for how a load behaves.
- **In scope:** the README, the authoring guide, the operations guide and the Airflow page.
- **Out of scope and left where they are:** the maintainers' documents, the ADRs (which keep their folder `docs/adr/`), the specs, the agents' documents, the glossary and the records document. They change only where a link into a moved page must follow.
- **The foundations document is deleted,** with the README's mention of it. It has strayed from what was built.
- **The records document stays untouched** and loses its mention in the README. It is a planning paper for maintainers.
- **No ADR is written and the glossary does not change.** A layout of documents can be moved again.

### 2. Where the pages are

- Plain Markdown, read on GitHub. No site generator.
- Four folders under `docs/`: `tutorials/`, `how-to/`, `reference/` and `explanation/`, and an index page `docs/README.md` that lists the pages by mode and by what the reader is trying to do.
- A page is named after what the reader wants, as `how-to/recover-from-a-failed-run.md`.
- **The two old guides are deleted with no redirect page.** No other repository of the owner's links them. Every link to them in the repo is corrected in the same change: the README, the step 1 spec, ADR 0018 and the dev machine's Airflow files.

### 3. The tutorial

One page, "Load your first CSV file".

- A `local` file source, one CSV file of Adventure Works sales orders, and a SQL Server in a container that the page starts.
- Its steps: write the project, `validate`, `preview`, `plan`, `run`, a second `run` that loads nothing, and `status`.
- No Oracle, no workbook, no remote source, no choice between alternatives.
- **Its project is real files in the repo beside the page,** with the data file. The YAML on the page is those files.
- It uses nothing of Azure. A reader with Docker and Git can finish it.

### 4. The how-to guides

Sixteen pages, one goal each. The build adds none without asking the owner.

1. Install scoot: the image, the binary, a server without access to the registry.
2. Connect to a SQL Server whose certificate is refused.
3. Connect to Oracle over TCPS.
4. Load a folder of CSV files, each once.
5. Load a workbook: `suggest`, `preview`, then a run.
6. Load an encrypted workbook.
7. Read data files from SFTP, FTP or S3.
8. Load only changed rows with a merge past a watermark.
9. Find and load the rows a merge missed: overlap, sweep, reread.
10. Recover from a failed or interrupted run.
11. Get past a broken or changed data file with `scoot files`.
12. Find out why a pipeline began to fail with `status --history`.
13. Repair a collation changed by hand.
14. Read an SSAS model in chunks.
15. Upgrade scoot.
16. Call scoot from Airflow. This is the present Airflow page, moved.

- **A how-to page assumes real servers.** It opens with what the reader needs (an Oracle source, an Airflow, an SFTP server) and sets none of it up.
- **Every host, login and secret is a reference to a variable,** so that the reader's servers go where the writer's stood.
- **It shows whole files,** each starting with a comment that gives its path in the project.

### 5. The reference pages

About twenty pages, one subject each. A reference page that describes keys, flags or codes has its table before any prose.

- **The three file kinds:** the project file with its environments; a source file for each source kind (Oracle, SQL Server, SSAS, `local`, `sftp`, `ftp`, `s3`); the pipeline file.
- **Strategies,** with first runs, guards and definition changes.
- **Types, for each source:** SQL Server, Oracle, SSAS, Parquet.
- **Data files:** file patterns and file columns, CSV, workbooks, loaded files.
- **The commands,** a page each. New text.
- **The codes,** one page. New text.
- **The variables scoot reads, the run record as `status` shows it, what a caller may rely on, and what is tested.**

Rules for them:

- **The present text is moved and split, and its claims are not changed.** A bullet that states several rules becomes several bullets. Nothing is added that the source does not state.
- **The reference fragments keep their present made-up names.** They show one key each, and renaming them would make the move more than a move.
- **A fragment is marked with what it is a part of:** a pipeline file, a source file or an environment. The mark is what lets a test validate it.
- **The commands reference** has, for each command, every flag it accepts, its exit codes and its `--format json` document where it has one.
- **The page of codes** has every block, skip, warning, error, check and doctor-warning code, each definition change code, read reason and event name, each with what it means and a link to the way out. The ways out that take several steps are how-to pages.
- **"What is tested" is one page.** Every statement of what is and is not tested moves there, and a one-line warning with a link stays beside the key it concerns. **The warning beside the first `s3` example stays there in full.**

### 6. The explanation pages

Five pages, and no more.

1. How a run works: the four stages, all or nothing, and what scoot records.
2. Choosing a strategy: when merge, sweep, reread or a full refresh is worth it, with the measured tables.
3. What a watermark loses in silence.
4. Why scoot never guesses a data file: nothing is sniffed, and a number is shown one fixed way.
5. How scoot knows a data file: by its name and its content.

The ADRs stay as they are and are linked from these pages. They are not rewritten into them.

### 7. The README

It keeps what scoot is in one paragraph, the layout of a project with one pipeline, the table of commands and the licence. It sends everything else to the docs index. The paragraph about `--sweep` and the exit codes move to reference.

### 8. The rules of a page

- A page opens with one sentence that says who it is for and what it gets them.
- A reference page that describes keys, flags or codes has its table before any prose.
- One rule to a bullet, on a page written new. A bullet moved from the guides keeps the form it had there.
- In a tutorial or a how-to guide, no paragraph and no step is over three sentences.
- **A page over 300 lines is split.** A page that is one lookup table is exempt, by name: the page of codes.
- The reference pages keep the plain style of the present guides. The README, the docs index, the tutorial, the how-to guides and the explanation pages are written in the voice of `docs/agents/brand.md`: addressed to the reader as "you", light and inviting, and never selling. The README's opening paragraph is the account of scoot given there, and may be changed only by the owner. The Diátaxis skill names a plain-language skill that is not installed on the dev machine; the work does not depend on it.

### 9. The dataset

- **Microsoft's Adventure Works, in its OLTP form,** is the one dataset of the tutorial and the how-to guides. Microsoft publishes it under the MIT licence, as backups for SQL Server and as CSV files of its tables. The SSAS VM already serves models built on it.
- **The repo carries a small extract only:** a few hundred sales orders as one CSV file for the tutorial, with Microsoft's licence text beside it.
- **Everything else is fetched by a committed script** and never committed: the backup that is restored on the SQL Server source, and the CSV files.
- **A committed script makes the forms the dataset lacks:** the tables in the Oracle source, Parquet files, and workbooks laid out as a person lays one out, with a title, subtotals and a total row.
- "Made-up names only, and fixtures generated, never gathered" was a rule of the file sources run and not a standing rule. It does not bar this dataset.

### 10. New claims, and where they are proved

- **Every command and every output in a new page is run against a real scoot before it is kept.**
- **Output is shown only where the reader must recognise something:** the tutorial, a failure's message, a preview. It is copied from a real run. Only the tutorial's is held by a test, because the text forms are no contract.
- **The run reports of the file sources work are mined only to fill these pages** and the page of codes. Nothing from a report becomes a page of its own. Where a report and the guides differ the guides are right, since they were corrected after it. Only one of the 48 reports has a section headed for authors and operators; in the others the material is under what was built and the calls made.
- **Each how-to page that reads a database or SSAS is run in full against the dev servers and the SSAS VM,** with the dataset loaded there by the committed script. The Airflow page is run on the dev machine's Airflow 3.1.7 against the dev servers, and says which version it was run on.
- **The owner approves the use of the Azure servers for this work.** The standing rule is unchanged: the session that builds it asks the owner once before it starts any server, and deallocates when it is done.
- **Remote file sources are proved on the dev machine's containers,** as the tests are. Amazon's S3 itself stays untested, and the pages say so.
- The "what is tested" page says which pages were run where.

### 11. The cold read

A reader who knows nothing of the repo follows the docs: an agent given the release and the docs, with no access to the repository.

- **Part one, on a container alone:** the tutorial, and the how-to guides for a folder of CSV files, a workbook, and a broken or changed data file.
- **Part two, on the dev machine:** three server how-to guides that the owner picks, with the Azure servers standing in for the reader's own. It tests whether a reader can put their own servers in from what the page says.
- Whatever the reader had to guess is corrected before the spec is done.

### 12. The build order

The plan agreed was six parts, the first blocking the others, which are independent of each other. The spec was built as fourteen tickets, made with the `spec-tickets` skill: the frame of the docs and the project-file page (#473); the move of the authoring guide but its Files section (#474), of that section (#475), and of the operations guide and the Airflow page (#476); the page of codes (#477); the commands reference (#478); the tutorial (#479); the dataset on the servers (#480); the how-to guides for data files (#481), for connecting and reading (#482), for loads and repairs (#483), and for installing, upgrading and Airflow (#484); the explanation pages, the README and the index (#485); and the cold read with the release procedure's step (#486).

The six parts of the plan:

1. **The move.** The reference pages made from the present text; the old guides and the foundations document deleted; links corrected; the pinned facts retargeted; the tests of section "Testing Decisions" that need no new page. No new claim.
2. **The page of codes** and its test.
3. **The commands reference** and its test.
4. **The tutorial,** its project, the extract of the dataset and its tests.
5. **The sixteen how-to guides,** with the dataset's scripts and the runs on the servers.
6. **The five explanation pages, the README and the docs index,** then the cold read and the step in the release procedure.

A ticket that changes what scoot does, after this spec, names the pages it changes.

## Testing Decisions

A good test here checks what a reader depends on: that an example is accepted by scoot, that a page lists what the code has, that a link lands, that the tutorial ends as the page says. It does not check how a page is worded beyond the sentences the owner ruled must stay.

Two seams that exist carry all of it. No seam is added. The owner agreed them.

One exception to "No seam is added": `cli.Flags`, one exported function of `internal/cli` that asks a command for its flags without running it, which the test of the commands pages calls. The owner approved it on 29 December 2026.

| Seam | What it runs | Holds |
|---|---|---|
| **The docs tests** | Go tests that read the Markdown, with no database, calling the engine's `Validate` and the CLI's own flag parsing in-process | Everything in the list below but the tutorial's run |
| **The engine interface with a real SQL Server** | The tutorial's project driven in-process against the container SQL Server, as the step 1 and file sources specs test a pipeline run | `validate`, `plan`, `run` and a second `run` that loads nothing: the rows in the target, and the output the page shows |

What the docs tests hold:

- **Every pinned fact, on its new page.** The three docs test files of today pin about 300 sentences to a file, and about 20 of those to a heading as well; a fourth test reads the authoring guide for the collation's repair. Each pin is carried to the page that now has its sentence, and its test is retargeted. **None is retired but those this spec names:** the four that hold the foundations document to its account of the SSAS client, which go with that document.
- **Every link lands,** on every page of the four folders, the index and the README.
- **Every YAML example passes `scoot validate`.** The whole files of a tutorial or a how-to page are assembled into one project for that page. A marked fragment of a reference page is spliced into a known-good file of the kind its mark names. An example that is not marked and is not a whole file fails the test.
- **The page of codes has every code the engine declares,** read from the engine's own declarations as the test that holds the specs to them reads them today.
- **Each command's page has every flag that command accepts.** The test asks the CLI which flags a command takes; it does not parse the help text.
- **Each reference page of a file kind has every key its JSON Schema allows.**
- **No page is over 300 lines** but the lookup tables named in the test.
- **The YAML on the tutorial's page equals the files of its project.**

Prior art: the tests that hold the guides today (sentences by file and by heading, links, the table of pipeline keys against the code, every code against the specs), and the database tests of a pipeline run over a `local` file source.

What no test holds, and what stands in for one:

- **A wrong description of a flag, a code or a key.** The tests find one that is missing, not one that is wrong. Review holds this.
- **The how-to guides, and output shown outside the tutorial.** They are run once when written. **The release procedure gains a step:** before each release the server how-to guides are run again against the servers and the cold read is done again.
- **The explanation pages and the measured figures.** The figures stay tied to the maintainers' documents that say how to measure them again.

The runs against the Azure servers and the cold read are proofs, not tests. Each is recorded in its pull request, with what was run and what was corrected.

## Out of Scope

- Any change to what a command does, prints or accepts.
- A documentation site, a search, versioned docs and translations.
- The maintainers' documents, the ADRs, the specs and the agents' documents, beyond links that must follow a moved page.
- A change to the glossary.
- Renaming the examples of the reference fragments to the dataset's names.
- A second tutorial.
- How-to guides beyond the sixteen.
- Setting up infrastructure in a how-to guide: a container for Oracle, an Airflow, an SFTP server.
- Testing Amazon's S3 itself.
- A test that holds shown output outside the tutorial.
- Generating reference pages from the code or from the schemas.

## Further Notes

- **The SSAS models on the VM are built on the Adventure Works warehouse,** not on the OLTP tables. The SSAS how-to guide will show other table names than the other pages, and says so.
- **Not established: the form of Microsoft's published CSV files.** If they are not plain CSV as scoot reads it with a `csv` block, the script that makes the extract and the folder of files rewrites them, and the pages say the files were made from the dataset.
- **The dev servers may not exist** when the how-to guides are built: the owner destroys them between rounds. The dataset's script must load a server from nothing.
- **The version the examples name** is the one the release that brings file sources will have. Whoever cuts that release checks the pages against it.
- **A how-to page may need a fact that no guide states.** It is then a new claim: it is run, and it is listed in the pull request for the owner to read.
- The owner's answers, 29 December 2026: the newcomer as the reader; the scope; move against rewrite; one tutorial; plain Markdown; a page of codes; every pin carried; whole files and marked fragments; no redirects; the reference by subject; a commands reference; the sixteen how-to guides; the five explanation pages; one page for what is tested; the README; the reports; no glossary entry for readers; the foundations document deleted; the tutorial's project in the repo; shown output; the rules of a page; the cold read in two parts; the six tickets; Adventure Works; the Azure servers; the seams; a test of every key; and a step in the release procedure.
