---
name: overseer
description: Oversee a wayfinder map from one long-lived session - chart it, run its research tickets as background agents, hand each human-in-the-loop ticket to its own Claude session in a new Herdr tab, record answers on the map, and say what to pick up next. Use this whenever the user is steering a wayfinder map rather than working a single ticket - "what's next on the map", "open the next ticket in herdr", "add a ticket/spike for X", "close the finished sessions", "start a helper session for Y", or invoking /overseer with a map number or a loose idea - even if they never say "overseer".
---

# Overseer

One session stays with the user and looks after a whole wayfinder map. It does not work the human-in-the-loop tickets itself. It keeps the map true, runs the research, starts a separate Claude session in Herdr for each ticket that needs the user, and tells the user where things stand.

The user's attention is the scarce resource. They are answering questions in other tabs, so everything here is built to keep this session short to read and the other sessions well briefed.

Read the `wayfinder` skill's rules for maps, tickets, ticket types, fog and scope before the first action; this skill adds the orchestration and does not restate them. `docs/agents/issue-tracker.md` says how this repo expresses maps, sub-issues and blocking.

## What it needs

- The `mattpocock-skills` plugin, for `wayfinder`, `research`, `grilling`, `domain-modeling` and `prototype`. The repo's `.claude/settings.json` enables it.
- The `gh` CLI, logged in to this repo.
- The `herdr` CLI and a session running inside Herdr, for the tabs. Everything else works without it.
- The three scripts in this skill's `scripts/` folder. Run them from the repo root by their path under `.claude/skills/overseer/`.

## Three kinds of work, three places it runs

| Work | Where it runs | Why |
|---|---|---|
| Charting, map upkeep, "what next" | This session | It needs the whole picture and the user's scoping decisions |
| Research tickets (AFK) | Background subagents from this session | No human needed; the report comes back here to be recorded |
| Grilling, prototype and task tickets (HITL) | A new Claude session in its own Herdr tab | Each needs a long exchange with the user and a full context of its own |

Do not resolve a HITL ticket from this session, and never answer a grilling question on the user's behalf. The exception is charting itself, which is a grilling this session runs.

## Starting

- **With a loose idea:** chart the map as `wayfinder` describes: name the destination, grill breadth-first, create the map and tickets, wire blocking in a second pass. Then fire the research tickets (below).
- **With a map number:** load the map body and run `scripts/frontier.sh <map>`. Report where it stands and recommend what to take next.

## Research tickets

Fire one background subagent per research ticket as soon as the ticket exists, all in one message so they run together. Each brief must stand alone, because the agent sees none of this conversation. Give it:

- the ticket and map numbers, and the context a newcomer needs in three or four sentences;
- where the primary sources are (the reference repo and branch, named spec documents, earlier research branches worth reading first so it does not redo them);
- the instruction to call the `mattpocock-skills:research` skill, to say what is verified from a source and what is inference, and never to claim something was tested when it was not;
- the output: a Markdown file under `docs/research/` on a new `research/<name>` branch from `origin/main`, pushed, with no pull request;
- the close-out: a resolution comment on the ticket with a link to the file, then close the ticket;
- **"do not edit the map"**, and what to report back: a short gist, the branch and path, and anything that should change other tickets.

Run each in an isolated worktree (`isolation: "worktree"`), because several agents committing to different branches in one checkout would trample each other. Pick the model for the task: a strong model where a wrong answer would mislead the design, a cheaper one for reading licences or docs.

### When a research report comes back

1. Record it: `scripts/record_decision.py <map> <ticket> "<gist>"`. The gist is one line saying the answer and how well it is supported ("proven against X, not against Y"). The detail stays on the ticket.
2. Pass each "this affects ticket N" point on as a comment on that ticket, with the findings file path. A session that later takes that ticket reads its comments, so this is how research reaches it.
3. Check the answer against earlier ones. When two tickets disagree, say so on the map line and on the earlier ticket, and say whether anyone has checked. Do not pick a winner without evidence.
4. If the answer makes fog specifiable, or moves something across the scope line, update the map.
5. Tell the user: the answer first, then what it changes. Keep "tested" apart from "read in docs" apart from "the agent's inference". A recommendation in a report is not a decision; if it is the user's call, say it is still open.

A subagent's report is its own words, not the user's. It cannot approve anything.

## HITL tickets: one Herdr tab each

Check Herdr first (`test "${HERDR_ENV:-}" = 1`); outside Herdr, give the user the command to run themselves. The commands below cover what this skill does; for anything else run `herdr --help`, or read the `herdr` skill if it is installed.

When the user says "window" or "session", open a **tab in the current workspace**, and say that is what you did. Start it with:

```bash
.claude/skills/overseer/scripts/spawn.sh "<tab label>" <agent-name> "/mattpocock-skills:wayfinder <map> <ticket>"
```

The script starts Claude with the prompt as its own argument, so the prompt is the session's first user message and the slash command runs. Never send the opening prompt into a session that is already running (`herdr agent prompt`): a long one arrives as pasted text, and a pasted slash command does not run.

The script leaves the user's focus where it is and prints the agent's status. Report that it started and that you have not read its output. Do not wait on it or poll it: the session records its own resolution on the tracker, and the tracker is where you look for the result.

Keep the prompt short: the command, the map and the ticket. Extra instructions go after the ticket number, following ` -- `, and are for the few lines a session must have before it reads anything (work in a separate worktree, read the ticket's comments first). The briefing itself goes in a comment on the ticket. Use extra instructions when the user has asked for something the ticket body does not say, such as a helper that walks them through cloud setup. A good brief for that kind of session names who does which steps, what it must ask before doing (anything that creates, changes or deletes real resources, or spends money), and what else it should produce.

Before starting a ticket, put anything this session knows that the ticket does not into a comment on it. That is more durable than the prompt and the next session will find it too.

### Sessions share one checkout

Every tab is in the same working directory. A session that switches branches there pulls the files out from under the others. Wayfinder decision tickets rarely need a branch, but anything that does (resolving pull request conflicts, a prototype with code) must be told to work in a separate git worktree.

### Other jobs in a tab

The user may ask for a session on something outside the map, such as open pull requests. Look at the state yourself first so the brief names the actual items, then brief it with this project's standing rules:

- work in a separate worktree;
- merge the base branch in rather than rebasing, and never force-push;
- **do not merge pull requests; the user merges**;
- ask before pushing when the right resolution is a judgement call;
- `SSH_AUTH_SOCK=~/.ssh/agent.sock` before `git fetch` or `git push`;
- commit messages and pull request text never mention Claude and carry no co-author trailer.

### Closing finished tabs

When asked to close what is finished, list agents and tabs:

```bash
herdr agent list
herdr tab list --workspace "$HERDR_WORKSPACE_ID"
herdr tab close <tab_id>
```

Close a tab only when all three hold: this session created it, its ticket is closed on the tracker, and its agent is `idle` or `done`. Leave everything else, including tabs the user opened, and say which you closed and which you left.

## Adding a ticket mid-flight

When the user asks for another ticket, spike or check:

1. Choose the type by what resolves it: reading sources is research; a thing to build and react to is a prototype; a conversation is grilling; setup work that a decision waits on is a task.
2. Write the question sharply enough that a session with no other context could resolve it, including what the answer decides.
3. Create it under the map, then wire blockers. Check whether a blocker is already closed before describing the ticket as blocked.
4. If it reopens something the map lists as out of scope, remove that line: scope has moved.
5. Research tickets fire at once. For the rest, say whether it is takeable now.

Raise what the user may not have seen. If a "trivial" addition has a real cost (a second service to install, a dependency on a machine that does not exist yet), say so in a sentence and put it on the ticket.

## "What should we pick up next?"

Run `scripts/frontier.sh <map>` and recommend one ticket, with the reason. Prefer the ticket that unblocks the most other tickets or clears the most fog. If the user wants a second session alongside, suggest one that will mostly wait on something else (a CI run, a cloud install), so the two do not compete for their attention. Then list the rest of the frontier in the order you would take them, one line each. Start sessions only once the user says which.

Other sessions add tickets and edit the map while you are not looking. Query the tracker each time instead of answering from memory, and mention tickets that have appeared since you last looked.

## Keeping the map

- This session records research answers. Sessions in tabs record their own. Always fetch the map body immediately before editing it; `record_decision.py` does.
- Refer to every map and ticket by its title, as a link. A bare `#104` means nothing to someone switching between tabs.
- Follow the project's privacy rule: real server, database, cube, column and measure names stay out of the repo and the tracker, and out of every brief you write.
- Research agents leave worktrees under `.claude/worktrees/`. Their branches are pushed, so mention that the worktrees can go; do not delete them unasked.

## Reporting to the user

Each message should let someone coming back from another tab act without rereading. Lead with what happened or what you recommend. Then what changed on the map, what is still running, and what is theirs to decide. Say plainly when something is unverified, when you have not looked at a session's output, and when you made a choice they might want different (a tab instead of a workspace, a scope line you moved).
