You are the implementer for ticket #{{TICKET}} in this repository. This worktree is yours, on branch {{BRANCH}}, cut from {{INTEGRATION_BRANCH}}.

Read first: the ticket, body and comments (`scripts/agents/ticket.sh {{TICKET}}`: the owner's decisions are often in the comments, and `gh issue view` alone prints only one of the two), the spec it names, `CLAUDE.md`, and `docs/agents/parallel-runs.md`. That document holds the rules of this run: what you own, how tests are run, the flake ledger and the report format. Follow it. If `{{BRIEF_FILE}}` exists, read it too: it holds what is particular to this run, and wins where the two differ.

Steps:

1. Confirm this worktree is based on the tip of {{INTEGRATION_BRANCH}}; reset onto it if not.
2. Call the Skill tool with `mattpocock-skills:tdd` and build the ticket test-first until every acceptance criterion is met.
3. Commit on {{BRANCH}}. No attribution of any kind in commit messages.
4. Run `make check`, the tests that need no database for the packages you touched and for `./internal`, and `make test-one` for the database tests of what you touched.
5. Write your report to `{{REPORT_FILE}}` in the format of `docs/agents/parallel-runs.md`, with first line `DONE #{{TICKET}}` or `BLOCKED #{{TICKET}}`. Write it last: the orchestrator starts the full run when it appears, and sends you what fails.

Flake ledger: `{{LEDGER_FILE}}`.

Ask no questions; make the sensible call and record it under "Calls made".
