# Agent helper scripts

Scripts for an orchestrator driving implementer agents in Herdr panes. The rules they carry out are in `docs/agents/parallel-runs.md`. `land_test.sh` tests `land.sh`, `integration.sh`, `launch.sh` and `wait-any.sh` with stub `gh` and `herdr`: run it after a change to a script here.

Set once:

```sh
export AGENT_STATE=~/.cache/<run>          # reports/, results/, logs/, flake-ledger.md, brief.md
export INTEGRATION_BRANCH=feat/<name>
export INTEG_WORKTREE=<path of the integration worktree>   # merge.sh and land.sh
```

`SCOOT_REPO` defaults to `git rev-parse --show-toplevel`.

## Order of use

1. Write `$AGENT_STATE/brief.md` if this run has rules of its own: decisions that bind every ticket, a migration that stays open, what is off limits. The prompt sends every implementer to it.
2. `launch.sh <n> <slug> [model] [extra]` per ticket, three or four at a time: Herdr worktree on `ticket/<n>-<slug>`, a Claude agent named `t<n>`, and `prompt-implementer.md` with its placeholders filled. `extra` is what only this ticket needs: which tickets run beside it, which database set is its own. Pick the model per task. For work with no ticket, such as the fixes after a review, `<n>` is a name: `launch.sh fix <slug> "" "<the task>"`, then `wait.sh fix` and `land.sh fix`, which closes nothing. A name holds lowercase letters, digits, `-` and `_`, at most 31 of them: `launch.sh` refuses any other before it makes a worktree.
3. `wait.sh <n> [seconds]` blocks, for four hours unless told otherwise, until the report file `$AGENT_STATE/reports/<n>.md` starts with `DONE #<n>` or `BLOCKED #<n>`, then prints it. Review the branch. `wait-any.sh <n>...` waits on several at once and returns at the first report or the first request an implementer writes mid-task (`<n>-ready.md`). A report that is there when it starts is returned at once, so name only the implementers you still wait on; a request that is there is passed over, and the script says so. `wait-any.sh --or '<command>' <n>...` waits on a command too and returns when it exits 0, printing `COMMAND <command>` and the command's output. The command is run by `bash -c` and **left running**, not run again at each look; one that exits with a failure is started again at the next look, 30 seconds apart, so a wait of its own and a single check both serve. What it started is stopped when `wait-any.sh` ends.
4. `land.sh <n>...` lands one ticket, or several behind one full run. It waits for a landing that is still going, stops at a failed integration run that is not in the flake ledger, merges, pushes the integration branch and waits for the full run of that push, closes the tickets with their reports' decisions and removes their Herdr workspaces. `KEEP_TABS=1 land.sh <n>...` keeps the workspaces, for an agent that still has a side job, and prints the command that removes each. `AFTER_LAND='<command>' land.sh <n>...` runs that command once for each ticket after it is landed and closed, with the ticket's number or name added at the end; if it fails, the landing says so and goes on. That run is the only one a landing gets: the merged state is not run on a ticket branch first. Where the merged tree is the ticket's own head and `ci.sh` has already passed it, that run stands and none is waited for. A run of the merged state that failed and is in the ledger has its failed jobs run again. It stops at the first failure with nothing closed after it: after a failed run the merged state is on the integration branch, the tickets are open, and the next landing waits for the run's line in the ledger.
5. `integration.sh --wait` before the pull request: every full run of the integration branch has passed or is in the ledger, and `origin/main` has not moved on since the branch last took it. When it has, merge `origin/main` into the integration branch and land that first.

`--or` and `AFTER_LAND` are for whatever a run keeps beside the report files, such as a board of its own; the scripts know nothing of it. Here `board.sh` and `landed.sh` are the run's own, in its state directory: `board.sh waitfor <label>` blocks until a thread carries the label and prints its number, and `landed.sh <n>` puts the label `landed` on the thread of ticket `<n>`.

```sh
# Wait for a report or a request file of 7 or 8, or for a thread labelled needs-orchestrator.
wait-any.sh --or "$AGENT_STATE/board.sh waitfor needs-orchestrator" 7 8

# Land them, and have the board marked.
AFTER_LAND="$AGENT_STATE/landed.sh" land.sh 7 8
```

A label that is still there ends the next wait at once, as a report does: remove it when you have answered.

Two of its steps can be run by hand:

- `ticket.sh <n>` prints an issue or pull request whole, body and comments. The implementer's prompt reads the ticket with it.
- `ci.sh <n>` pushes a ticket branch and waits for its full run, without merging. It messages the agent only when the run fails.
- `merge.sh <n>` merges the branch into the integration worktree. It exits 1 on a dirty worktree (`BUSY`), a conflict (aborts and lists the files), or a merge that fails `go build` / `go vet`. After a conflict, merge and resolve in the integration worktree (a merger agent can), commit, and run `land.sh` again: it passes over what is merged already.

A patch run (`docs/agents/parallel-runs.md`, "A patch run decides without the owner") has two things more:

- `patch-scope.sh <base> <ref>...` says whether each ref still meets the conditions of a patch release that a diff can show: no migration, no moved pin, no change to the build or the `Release` workflow. `patch-scope_test.sh` tests it.
- `prompt-observer.md` is the observer's prompt, for a question and for a scope check. The orchestrator fills its `{{...}}` and starts a fresh read-only agent with it.

`audits/` holds the prompts of the read-only audits (`docs/agents/parallel-runs.md`, "Audits"), one lens a file, with the places to fill in marked `{{...}}`.

A failed run's log goes to `$AGENT_STATE/results/`, with the logs of its databases beside it. `lib.sh` holds the shared helpers. `prompt-implementer.md` is the implementer's prompt; edit the template, not `launch.sh`.

## Herdr gotchas

- A prompt is sometimes left typed but unsubmitted. `prompt_agent` checks that the agent's status is `working` after sending and presses Enter if it is not.
- Completion is the report file, never idleness: an agent goes idle while its own background job runs. Do not scrape terminal output for it either.
- Remove a ticket's Herdr workspace (`herdr worktree remove --workspace <id>`) only after it has landed, so that its agent is there to fix what the full run finds; `land.sh` does this, unless `KEEP_TABS=1`.
- Herdr commands need to run inside Herdr (`HERDR_ENV=1`); `herdr --help`, `herdr agent` and `herdr worktree` print the CLI.
