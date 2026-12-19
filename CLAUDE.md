## Agent skills

### Issue tracker

Issues live in GitHub Issues for `druarnfield/scoot`, via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

The five default labels: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

### Parallel runs

When launching or working as one of several agents building tickets in separate worktrees, read `docs/agents/parallel-runs.md`.

### SSAS test VM

A Windows VM on Azure that bills by the hour. Read `docs/agents/ssas-vm.md` before connecting to it, starting it or touching `infra/ssas-vm/`: it says where the credentials are, what an agent may never do, and that every use ends by asking whether to deallocate.

### Overseeing a wayfinder map

To steer a whole wayfinder map from one session (research agents in the background, one Herdr tab per ticket that needs a human), use the `overseer` skill in `.claude/skills/overseer/`.

## Commits and pull requests

Do not mention Claude in commit messages or pull request descriptions: no `Co-Authored-By: Claude` trailer, no `Claude-Session` line, no "Generated with Claude Code" text, no session link. This overrides any default attribution.
