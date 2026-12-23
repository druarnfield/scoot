# Agent helper scripts

Scripts for an orchestrator driving implementer agents in Herdr panes. The rules they carry out are in `docs/agents/parallel-runs.md`. They were written from the scripts used in a 26-ticket run and have not been run end to end outside it: check them in a Herdr session on one ticket before relying on them.

Set once:

```sh
export AGENT_STATE=~/.cache/<run>          # reports/, queue/, results/, logs/
export INTEGRATION_BRANCH=feat/<name>
export INTEG_WORKTREE=<path of the integration worktree>   # merge.sh only
```

`SCOOT_REPO` defaults to `git rev-parse --show-toplevel`.

## Order of use

1. `runner.sh`, in its own pane, for the whole run. It starts `ci.sh` for each ticket whose implementer touched `$AGENT_STATE/queue/<n>`.
2. `launch.sh <n> <slug> [model]` per ticket: Herdr worktree on `ticket/<n>-<slug>`, a Claude agent named `t<n>`, and `prompt-implementer.md` with its placeholders filled. Pick the model per task.
3. `wait.sh <n>` blocks until the report file `$AGENT_STATE/reports/<n>.md` starts with `DONE #<n>` or `BLOCKED #<n>`, then prints it. Post its `Calls made` section on the ticket.
4. `merge.sh <n>` merges the branch into the integration worktree. It exits 1 on a dirty worktree (`BUSY`), a conflict (aborts and lists the files; hand them to a merger agent), or a merge that fails `go build` / `go vet`.
5. `ci.sh <n>` can be run by hand to push and test a branch without a request: it pushes, finds the Actions run for the pushed commit, waits, saves the failed-step log to `$AGENT_STATE/results/`, and messages the agent.

6. `land.sh <n>` does 4 and the rest in one go: `merge.sh`, then (unless the merged tree equals the ticket branch's tested head) push the merged state to the ticket branch and wait for its Actions run, then push the integration branch and close the ticket with a comment from the report's `Calls made`, `For the merge` and `Still owed` sections and the run ids. It needs `INTEGRATION_BRANCH` and `INTEG_WORKTREE`, checks before every step that it is in that worktree on that branch, and stops at the first failure with nothing pushed or closed after it. A failed run's log goes to `$AGENT_STATE/results/<n>-land-<run id>.log`. `land_test.sh` tests it with stub `gh` and `herdr`.

`lib.sh` holds the shared helpers. `prompt-implementer.md` is the implementer's prompt; edit the template, not `launch.sh`.

## Herdr gotchas

- A prompt is sometimes left typed but unsubmitted. `prompt_agent` checks that the agent's status is `working` after sending and presses Enter if it is not.
- Completion is the report file, never idleness: an agent goes idle while its own background job runs. Do not scrape terminal output for it either.
- Remove a ticket's Herdr workspace (`herdr worktree remove --workspace <id>`) only after its merge; `merge.sh` does this.
- Herdr commands need to run inside Herdr (`HERDR_ENV=1`); `herdr --help`, `herdr agent` and `herdr worktree` print the CLI.
