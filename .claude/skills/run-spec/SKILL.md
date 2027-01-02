---
name: run-spec
description: Orchestrate the build of a scoot spec's tickets on one integration branch, with implementers in Herdr worktrees and every landing behind a full run.
disable-model-invocation: true
---

# Run a spec

You are the **orchestrator**. The goal is the whole spec on one integration branch, every ticket closed, and a pull request to `main` that the owner merges.

The rules of a run are in `docs/agents/parallel-runs.md` and the scripts in `scripts/agents/README.md`. This skill is the order of work around them. A brief the owner names for this run wins over all three. A patch release is run with `run-patch-release`, not this skill.

## 1. Read

Read whole: the spec file, `docs/agents/parallel-runs.md`, `scripts/agents/README.md`, `docs/agents/amending-rules.md`, and every ticket with its blocking edges and its `Owns`.

## 2. Set up

- State in `~/.cache/scoot-<run>/`: `reports/`, `results/`, `logs/`, `notes/`, `flake-ledger.md`, `calls.md`, `rulings.md`, `fix-list.md`, `untested.md`, `env.sh` with the variables the scripts' README names, and `brief.md` with what binds every implementer of this run.
- Fast-forward the main checkout, which the scripts are read from, and tell the owner.
- The integration branch `feat/<name>` from `origin/main`, in a worktree of its own.
- A list `landed.md` in the state directory, which you add to at each landing. No pull request to `main` yet: an open one, draft or not, runs every push to the integration branch a second time. It is opened at the end of the stage.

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
2. `What an author or operator meets` is read for calls the owner would overturn: those go to the owner now too. `land.sh` appends the section to `calls.md`.
3. Each request under `Rule amendments` goes to the owner (`docs/agents/amending-rules.md`).
4. Each "not run" is weighed: `ci.sh <n>` before landing when the ticket adds a container, has code that differs on Windows, is a checkpoint, or lists a test it did not run.
5. `What the pages now say` is read before the landing.

**Conflicts.** `git merge-tree --write-tree` between the tip and each reported branch, and between reported branches, tells you before `land.sh` does. A branch that conflicts is merged with a named tip, once, by its own implementer, who then marks the report's second line `MERGED <tip>`. A merger agent on the strongest model does it only when the implementer is gone, and reads the whole diff of each shared package, since a merge that applies cleanly can still be wrong.

**Land.** `land.sh <n>...`, with every reported ticket of the batch that merges cleanly in the one call: a landing is one full run however many tickets it holds. A checkpoint lands after the owner approves its pull request into the integration branch, and its own full run passes before the owner is asked.

**A failed run.** Every failure gets a ledger line with its exact text. Diagnose at the first sighting when the text points at the product: a table left behind, a call that did not return, a wrong message. Re-run the failed jobs only after the line is written.

**After a landing.** Add to `landed.md`, and tell the next tickets which note to read. Then bring the run's three lists up to date, since your context will be summarised and these will not: `rulings.md` (each answer of the owner's, with the date and what it settled), `fix-list.md` (what is put off to the fix pass), `untested.md` (each "not run or measured" that no later ticket picked up).

## 6. Keep the owner current

Decisions as they arrive. At each checkpoint, and when the owner returns, a shortlist from `calls.md` since the last time: the calls that cost data or a failed run in ordinary use, that took one of two readings of the spec, or that are hard to change after release, each with what happens today, the other choice and your recommendation. The owner reads twenty; nobody reads three hundred.

## 7. The end of a stage

When the last ticket of a stage has landed, and before the next stage's tickets are far along:

1. `scripts/agents/integration.sh --wait` passes.
2. The audits, side by side: one read-only agent for each prompt in `scripts/agents/audits/`, on the tip. Read every findings file whole before you tell the owner anything of it.
3. The owner rules on the findings that are a choice, and on the shortlist of calls.
4. The fix pass: implementers by area with lists that share no file (`launch.sh <name> <slug> "" "<the task>"`), each fix begun with a failing test, with `fix-list.md` among their lists. The documents' implementer lands last and merges the others' tip.
5. The `code-review` skill on the stage's diff.
6. Each undiagnosed ledger entry is filed as an issue with its lines, and each entry of `untested.md` that needs what no agent has (a real service, a machine, a program only the owner can open) is put to the owner.
7. The stage's pull request to `main` is opened, ready and not a draft, with `landed.md`, the owner's rulings and what is untested in its body. The owner merges it, and the next stage's integration branch is cut from `main`.

At the end of the last stage, remove the worktrees and every branch pushed for a measurement.

## 8. Handing the run over

When the owner ends your session before the run is over, write `handoff.md` in the state directory: what a fresh orchestrator cannot read from the lists there. The owner starts the next session with `/run-spec` and names that file as its brief.

Bring `landed.md` and the three lists of step 5 up to date first. The file points at them and repeats nothing they hold.

- **In flight.** Each agent at work, each landing and each run on a runner that has not ended: its name or id, what it waits for, and the next command.
- **What ends with you, and what goes on.** Your waits and watches end with the session: list each one to start again. List what runs on without you: Herdr agents, containers you started, branches you pushed for a measurement, and the state of each Azure server.
- **Owed to the owner.** Each question put and not answered, and each thing promised for the stage's pull request.
- **A yes of this session ends with it.** Name each permission the owner gave for the session (an Azure server, a long measurement, infrastructure), and say that the next session asks again.

It is done when each thing it calls alive has been checked against what is running: `herdr agent list`, `docker ps`, `gh run list`, `git worktree list`.
