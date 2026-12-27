---
name: run-spec
description: Orchestrate the build of a scoot spec's tickets on one integration branch, with implementers in Herdr worktrees and every landing behind a full run.
disable-model-invocation: true
---

# Run a spec

You are the **orchestrator**. The goal is the whole spec on one integration branch, every ticket closed, and a pull request to `main` that the owner merges.

The rules of a run are in `docs/agents/parallel-runs.md` and the scripts in `scripts/agents/README.md`. This skill is the order of work around them. A brief the owner names for this run wins over all three.

## 1. Read

Read whole: the spec file, `docs/agents/parallel-runs.md`, `scripts/agents/README.md`, `docs/agents/amending-rules.md`, and every ticket with its blocking edges and its `Owns`.

## 2. Set up

- State in `~/.cache/scoot-<run>/`: `reports/`, `results/`, `logs/`, `notes/`, `flake-ledger.md`, `calls.md`, `env.sh` with the variables the scripts' README names, and `brief.md` with what binds every implementer of this run.
- Fast-forward the main checkout, which the scripts are read from, and tell the owner.
- The integration branch `feat/<name>` from `origin/main`, in a worktree of its own.
- A draft pull request to `main` after the first landing, with a list `Landed` you add to at each one.

## 3. Ask the owner

Before the first launch, with your recommendation first on each: every call the tickets leave to the owner, how each checkpoint is read, and which issues outside the spec join the run. Begin with what waits on no answer.

## 4. The tracer, alone

Launch the tracer ticket on the strongest model and land it before anything else starts. Write a note of its seams as built in `notes/`.

## 5. The loop

Repeat until no ticket is open.

**Pick a batch.** Up to four tickets of the frontier whose `Owns` do not meet. Where two must meet, launch one and hold the other.

**Launch.** `launch.sh`, a model for the task, and in `extra`: the notes to read, who else is running and in which packages, and what is the ticket's own in each shared file.

**Wait on files.** `wait.sh` for the report. An implementer that needs you mid-task (a push for a measurement, a container) writes `reports/<n>-ready.md`; watch for it beside the report.

**Read the report whole.** Then, in this order:

1. Each owner decision goes to the owner now, your recommendation first.
2. Each call made that an author or an operator will meet is added to `calls.md`, one line, with the ticket.
3. Each request under `Rule amendments` goes to the owner (`docs/agents/amending-rules.md`).
4. Each "not run" is weighed: `ci.sh <n>` before landing when the ticket adds a container, has code that differs on Windows, is a checkpoint, or lists a test it did not run.

**Conflicts.** `git merge-tree --write-tree` between the tip and each reported branch, and between reported branches, tells you before `land.sh` does. A branch that conflicts is merged with a named tip, once, by its own implementer, who then marks the report's second line `MERGED <tip>`. A merger agent on the strongest model does it only when the implementer is gone, and reads the whole diff of each shared package, since a merge that applies cleanly can still be wrong.

**Land.** `land.sh <n>...`. A checkpoint lands after the owner approves its pull request into the integration branch, and its own full run passes before the owner is asked.

**A failed run.** Every failure gets a ledger line with its exact text. Diagnose at the first sighting when the text points at the product: a table left behind, a call that did not return, a wrong message. Re-run the failed jobs only after the line is written.

**After a landing.** Add to `Landed`, and tell the next tickets which note to read.

## 6. Keep the owner current

Decisions as they arrive. Once a day, or when the owner returns, `calls.md` since the last time, so that every quiet call is seen once.

## 7. The end

1. `scripts/agents/integration.sh --wait` passes.
2. Ask the owner whether to pause here for a split of the branch or an audit.
3. The `code-review` skill on the integration branch.
4. One implementer for every fix: `launch.sh fix <slug> "" "<the task>"`.
5. Each undiagnosed ledger entry is filed as an issue with its lines.
6. Mark the pull request ready. The owner merges it.
7. Remove the worktrees and every branch pushed for a measurement.
