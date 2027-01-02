# Running many implementer agents at once

Read this before launching, or working as, one of several agents that each build a ticket in their own worktree. Helper scripts: `scripts/agents/README.md`; `scripts/agents/land.sh <n>...` merges one ticket or several, verifies the merged state, pushes and closes them, stopping at the first failure.

## Roles

- **Orchestrator.** Owns the integration branch (`feat/...`) and everything that touches it: every merge, conflict resolution (by a merger agent working in an integration worktree), pushing, and closing tickets. It names the report file and the flake ledger for the run.
- **Implementer.** Owns one ticket branch (`ticket/<n>-<slug>`) in one worktree and commits there. It finishes on that branch as cut and leaves the merge to the orchestrator: implementers who re-merged a moving integration tip cost hours. When its branch conflicts with the tip, the orchestrator names one tip and the implementer merges that tip, once, and writes `MERGED <tip>` as the second line of its report: in the run of spec #394 that took minutes where a merger agent, who wrote neither side, took an hour and changed behaviour outside the conflicts. It does not push, open pull requests, edit issues, or touch another worktree.

## How many at once, and what each owns

- **Land a batch behind one run.** `land.sh <n> <m>` takes several tickets whose files do not meet. `git merge-tree --write-tree` between the reported branches says beforehand whether they do; a run is split only when it fails.
- **Three or four implementers at a time.** More than that and the merges cost more than the waiting saved: the orchestrator reads every report, and each landing is a full run.
- **Each ticket of a batch owns its files.** In the run of spec #321 four of the first eight tickets met in the same four files, two guides, one Go file and one image test, and each merge took a merger agent on the strongest model. Before a batch starts, the orchestrator tells each implementer, in `launch.sh`'s `extra`, which section of a shared guide is its own and that its tests go in a file of their own.
- **A list every ticket adds a case to is a seam.** A list of source kinds or strategies, `validate`, a generated schema, a contract test, `compose.yaml`: add your case beside the others and change no case that is not yours, so that two tickets merge by keeping both. In the run of spec #394 two source kinds built side by side met in 24 files. The `spec-tickets` skill makes the slots beforehand where it can.
- **Work without a ticket goes the same way.** The fixes after a review are launched with a name in place of the number, `launch.sh fix <slug> "" "<the task>"`, and landed with `land.sh fix`.

## Tests

- Locally, run only the tests you are working on: `make test-one RUN=<names> PKG=<package>`. Two agents to a set of databases: give the others `DATABASE_SET=2`, on every call.
- The orchestrator starts every full run, once the implementer has reported, and sends the failures back. It is made on GitHub Actions: format and vet, the whole Go suite against all three databases, the image build and the image tests, the same suite under the race detector, the rebuild check of `third_party/` (`Changed drivers`), and on Windows the build of `scoot.exe`, the Go tests that need no database and one pipeline through it. The workflow runs on pushes to `ticket/**` and `feat/**` and on pull requests. `scripts/agents/ci.sh <n>` pushes a ticket branch and reads its result. It takes about 10 minutes.
- A branch that differs from `main` in documents alone (`docs/**` but for `docs/tutorials/` and the one how-to page a database test reads, `GLOSSARY.md`, `README.md`, `CLAUDE.md`, `CODING_STANDARDS.md`) gets the cheap checks only: format, vet, the lints and the Go tests that need no database, in under five minutes, with the heavy jobs skipped and the run a `success` all the same. A ticket cut from an integration branch that holds code is not such a branch, and a push to `feat/**` runs everything whatever the ticket touched (`docs/maintainers/testing.md`).
- Full suites side by side on one machine against shared databases produced false failures and hid a real one.
- The run tests the committed head, so commit first. Image tests belong to that run and are not run locally.
- A full run reports against a clean machine with its own databases: treat every failure it reports as real. When the database could be the cause, read its logs, which a failed run keeps (`docs/maintainers/testing.md`). For a deadlock (error 1205) they hold SQL Server's own report of both sides: read it before the ledger line is written.
- **A landing is run once, on the integration branch.** `land.sh` pushes the merged state there and waits for that run; it is not run on a ticket branch first. Until the release of 0.3.1 it was run on both, and with a draft pull request open on a third: sixteen tickets made some fifty full runs, each tree tested three times. In the run of spec #286 three runs of the integration branch failed while the ticket branches passed, and nobody saw it for a day, so `land.sh` stops at a failed run that is not in the flake ledger. Once the failed run of a merged state is in the ledger, `land.sh` runs its failed jobs again by itself. Before the pull request, `scripts/agents/integration.sh --wait` must pass.

## The flake ledger

A test that fails and then passes on a re-run is recorded. Append one line to the ledger file the orchestrator names: test name, exact error text, commit, Actions run id, date. The same error text three times is a bug to investigate, not load. An entry still undiagnosed when the run ends is filed as an issue with its ledger lines: the ledger lives in the run's cache and is lost.

Eight agents each re-ran `Failed to receive TDS packet` and moved on. It was the `mssql` extension failing on an interrupted `poll()`, fixed by ADR 0009. The extension and the fix are both gone.

## Reports

An implementer ends by writing its report to the file the orchestrator names. Each part after the first line is a section under a heading of its own, in this order, what the orchestrator acts on first:

1. First line `DONE #<n>` or `BLOCKED #<n>`.
2. `Owner decisions`, when the ticket or its spec names a call as the owner's: those calls only, here and not in `Calls made`.
3. `What an author or operator meets`: each call of yours that a person writing a pipeline or running scoot can observe, one sentence each. A key's name, default or where it is accepted; what is refused and in what words; a code, an event or an exit code; a limit; what a command prints; what is recorded; when a file is read again; when rows leave the target; which of two readings of the spec you took.
4. `Rule amendments`, when a rule of the repo did not fit (`docs/agents/amending-rules.md`).
5. `Not run`: what was not run or measured.
6. `What the pages now say`: each new or changed sentence on a user page (`docs/` but for `docs/maintainers/`, `docs/agents/`, `docs/specs/` and `docs/adr/`), named with the test or the run that holds it, or `held by nothing`. The orchestrator reads it before the landing.
7. `What was built`.
8. `How it was verified`.
9. `Calls made`: every other decision taken where the spec was silent or contradicted itself.

Under "How it was verified", a test is listed as passing only when it was run by its name and seen to pass: a filter such as `-run S3` runs only the tests whose names hold it. In the run of spec #394 a test reported as verified had never run, and failed on the first full run. What was not run goes under `Not run`.

An implementer that needs the orchestrator before it is done (a push for a measurement on a runner, a container, a call that is the owner's) writes it to `<n>-ready.md` beside its report, with the options and its recommendation, and carries on with what does not wait. The orchestrator watches for that file with `wait-any.sh`, not the pane: a request typed into a pane waited two hours in the run of spec #394.

The orchestrator puts each owner decision to the owner as the report arrives, not in a batch at the end. `land.sh` posts `Owner decisions`, `What an author or operator meets`, `Calls made` and `Rule amendments` as the closing comment on the ticket, and appends the second and the last to the run's `calls.md`: in the run of release 0.3.2 five recorded amendments were in the reports alone, and the owner reads amendments where he reads calls. In the run of spec #394 both kinds of call sat under one heading: 279 that an author or operator meets reached the owner only at the end, among 536.

## Audits

An audit is a read-only agent with one lens over the whole integration branch: it reads across tickets, which no implementer does. The lenses are prompts in `scripts/agents/audits/`. Each auditor changes nothing, starts no agent of its own, and writes one findings file. In the run of spec #394 five of them found, by reading, what 40 tickets' own tests and every full run had passed: a file name that loaded another file's rows, a dropped target rebuilt without its loaded files, cell values in the run's record.

**A patch run has no audits.** It has one code review of the integration branch in their place, and its fix pass works from that review (`docs/maintainers/releasing.md`, "A patch release"). The audits read where features meet, and fixes that share no code meet little. Until 0.3.1 every run had them, and that release of three features had four.

A finding from reading is a claim. Its fix starts with a test that fails for the reason the finding gives; where no such test can be made, the finding did not hold, and the report says so.

## A patch run decides without the owner

A **patch run** builds a patch release (`docs/maintainers/releasing.md`, "A patch release") with the `run-patch-release` skill. By the owner's ruling of 1 January 2027 its orchestrator does not take each call to the owner. It settles them with an **observer**, and the owner reads what they settled in the pull request, before merging. In every other run this section does not apply and the calls go to the owner.

**The observer** is a read-only agent on the strongest model, started fresh for each question from `scripts/agents/prompt-observer.md`. It reads the run's state files and the repository, and writes one answer file. A fresh one each time, because an observer that has followed the run comes to see it as the orchestrator does.

**The two may settle:**

- a call inside a ticket's ruling: how a thing is built, and which of two readings of the ticket is taken;
- the words of a message, an error or a page;
- which findings of the review are fixed now and which are filed as issues;
- what is recorded as untested;
- putting a ticket out of the release when it proves bigger than a fix. The ticket stays open, leaves the milestone, and the pull request says why.

**These wait for the owner, however much the two agree:**

- a change that breaks a condition of a patch release: a migration, a move of DuckDB, go-ora or go-mssqldb, a change to the build or the `Release` workflow, a new strategy or source kind;
- a rule amendment (`docs/agents/amending-rules.md`);
- a new key, flag, exit code or result field (ADR 0007), unless the ticket's ruling names it;
- a ticket that needs a ruling the owner did not give;
- adding a ticket to the release;
- starting or deallocating an Azure server beyond the one yes the run began with, and everything a doc under `docs/agents/` says an agent may never do.

**How a question is put.**

1. The orchestrator writes the question to `observer/<n>-question.md`: what must be decided, the options, where to look. It holds no recommendation.
2. The orchestrator writes its own answer and reasons to `observer/<n>-orchestrator.md`, and only then starts the observer, which answers blind in `observer/<n>-observer.md`. An agent shown a recommendation tends to confirm it.
3. **The same answer:** it is done, and one line goes to `calls.md` with the question, both answers and what was done.
4. **Two answers:** each reads the other's reasons, once, and gives a final answer. If they now agree it is done, and the line in `calls.md` says who moved and why.
5. **Still two answers, or either says `OUT OF SCOPE` or `NEEDS THE OWNER`** at any point: it waits for the owner. A doubt about scope is not argued with: scope is what the owner has not handed over.

**What waits, waits alone.** The orchestrator writes the question as a comment on the ticket, with both answers and reasons and its recommendation first, adds a line to `waiting.md`, and sends the owner a push notification where its session can. The ticket is held and every other ticket goes on. The owner's answer goes to `rulings.md`.

**An implementer in a patch run** reports as in any run. Its owner decisions go to the orchestrator, who puts them as questions; a ticket it finds it cannot build inside the conditions of a patch release it reports `BLOCKED`, with the condition.

## Long measurements

A measurement that will take more than 30 minutes goes to the owner before it starts, with three things from a small trial of it:

- how long the whole of it will take, and what the shortest version is that still answers the question;
- what the time is spent on. For SQL Server that is its waits and its memory: a server short of memory times its disk;
- when it stops by itself.

While it runs, the orchestrator waits with `wait.sh <n> <seconds>`, with more seconds than the measurement's own end: the default of four hours ended in the middle of one in the run of spec #321. A measurement that takes hours writes a line of status to a file as it goes, as `make measure-sweep-large` does, so that asking how far it is costs one read.

One in the run of spec #286 went on for most of a night on a server of 3 GB, and its figures were thrown away.

## Verdict scripts

A script that prints a verdict (`pass`) fails when no case ran: all groups skipped for a missing prerequisite is not a pass.

## Shared resources

- The compose test databases serve every worktree: leave them running. `make databases` stops rather than recreate one. For other ports or more memory use a set of your own (`DATABASE_SET`); `RECREATE=1` on the shared set is the orchestrator's.
- A ticket that edits `compose.yaml` says so at the top of its report, and the orchestrator merges it when no agent is mid-run, then recreates the shared set once.
- Docker is shared: prune nothing.

## Models

The orchestrator picks a model per task. A smaller model fits docs, schema generation and keep-both-sides merges; the strongest fits the write path, locking, crash safety and type mapping.
