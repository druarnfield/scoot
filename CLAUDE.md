## Agent skills

### Issue tracker

Issues live in GitHub Issues for `druarnfield/scoot`, via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

The five default labels: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

### Parallel runs

When launching or working as one of several agents building tickets in separate worktrees, read `docs/agents/parallel-runs.md`.

### Specs into tickets, and building them

To break a spec into tickets use the `spec-tickets` skill, and to build a spec's tickets as the orchestrator use `run-spec`, both in `.claude/skills/`. They take the place of `to-tickets` and `implement-spec` here.

### SSAS test VM

A Windows VM on Azure that bills by the hour. Read `docs/agents/ssas-vm.md` before connecting to it, starting it or touching `infra/ssas-vm/`: it says where the credentials are, what an agent may never do, and that starting or deallocating it needs the owner's yes first. The same page covers the test domain beside it, `infra/ssas-domain/`: a domain controller and a client, for logins with Windows authentication.

### Dev servers on Azure

Three Linux VMs on Azure (a SQL Server target, a SQL Server source and an Oracle source) that bill by the hour, on a pay-as-you-go subscription. Read `docs/agents/dev-servers.md` before connecting to them, starting them or touching `infra/dev-servers/`: it says where the credentials are, what an agent may never do, and that starting or deallocating them needs the owner's yes first.

### Airflow on the dev machine

An opt-in Airflow 3.1.7 that schedules scoot against the dev servers. Read `docs/agents/airflow.md` before starting it, running its DAG or touching `infra/airflow/`: it says how to start and stop it, where its secrets are, and what an agent may never do.

### Code-page Oracle

An opt-in Oracle Free 26ai on the dev machine whose character set is not UTF-8. Read `docs/agents/oracle-codepage.md` before starting it, testing against it or touching its service in `compose.yaml`: it says how to start and stop it, what an agent may never do, and why there is no test 19c.

### Overseeing a wayfinder map

To steer a whole wayfinder map from one session (research agents in the background, one Herdr tab per ticket that needs a human), use the `overseer` skill in `.claude/skills/overseer/`.

### Scoot's brand

Before writing or rewriting the README, the docs index, a tutorial, a how-to guide or an explanation page, read `docs/agents/brand.md`: it has the one-paragraph account of what scoot is, the voice by kind of page, and what only the owner may change.

### Amending a rule

When a rule of the repo (a convention's test, an ADR, the glossary, these docs, a spec) has resisted two attempts to fit it, or fitting it makes the result worse, read `docs/agents/amending-rules.md`: it says how to ask the owner for an amendment and how to carry on meanwhile.

## Commits and pull requests

Do not mention Claude in commit messages or pull request descriptions: no `Co-Authored-By: Claude` trailer, no `Claude-Session` line, no "Generated with Claude Code" text, no session link. This overrides any default attribution.
