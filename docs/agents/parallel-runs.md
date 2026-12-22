# Running many implementer agents at once

Read this before launching, or working as, one of several agents that each build a ticket in their own worktree. Helper scripts: `scripts/agents/README.md`; `scripts/agents/land.sh <n>` merges, verifies the merged state, pushes and closes a ticket, stopping at the first failure.

## Roles

- **Orchestrator.** Owns the integration branch (`feat/...`) and everything that touches it: every merge, conflict resolution (by a merger agent working in an integration worktree), pushing, and closing tickets. It names the report file and the flake ledger for the run.
- **Implementer.** Owns one ticket branch (`ticket/<n>-<slug>`) in one worktree and commits there. It finishes on that branch as cut and leaves the merge to the orchestrator: implementers who re-merged a moving integration tip cost hours. It does not push, open pull requests, edit issues, or touch another worktree.

## Tests

- Locally, run only the tests you are working on: `make test-one RUN=<names> PKG=<package>`.
- The full run is made on GitHub Actions: format and vet, the whole Go suite against all three databases, the image build and the image tests, the same suite under the race detector, the rebuild check of `third_party/` (`Changed drivers`), and on Windows the build of `scoot.exe`, the Go tests that need no database and one pipeline through it. The orchestrator pushes the ticket branch (the workflow runs on pushes to `ticket/**` and `feat/**` and on pull requests) and reads the result:
  `gh run list --branch <branch>`, then `gh run watch <id> --exit-status` or `gh run view <id> --log-failed`. It takes about 4 minutes.
- Full suites side by side on one machine against shared databases produced false failures and hid a real one.
- The run tests the committed head, so commit first. Image tests belong to that run and are not run locally.
- A full run reports against a clean machine with its own databases: treat every failure it reports as real.

## The flake ledger

A test that fails and then passes on a re-run is recorded. Append one line to the ledger file the orchestrator names: test name, exact error text, commit, date. The same error text three times is a bug to investigate, not load.

Eight agents each re-ran `Failed to receive TDS packet` and moved on. It was the `mssql` extension failing on an interrupted `poll()`, fixed by ADR 0009. The extension and the fix are both gone.

## Reports

An implementer ends by writing its report to the file the orchestrator names:

1. First line `DONE #<n>` or `BLOCKED #<n>`.
2. What was built.
3. How it was verified, with the Actions run id.
4. A section headed `Calls made`: every decision taken where the spec was silent or contradicted itself.

The orchestrator posts `Calls made` as the closing comment on the ticket, so the decisions are findable from the issue.

## Shared resources

- The compose test databases serve every worktree: leave them running.
- Docker is shared: prune nothing.

## Models

The orchestrator picks a model per task. A smaller model fits docs, schema generation and keep-both-sides merges; the strongest fits the write path, locking, crash safety and type mapping.
