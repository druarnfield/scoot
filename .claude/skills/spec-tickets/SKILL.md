---
name: spec-tickets
description: Break a scoot spec into tickets that several agents can build side by side without meeting in the same files.
disable-model-invocation: true
---

# Spec tickets

Break a spec into **tickets**: tracer-bullet vertical slices, each declaring what **blocks** it and what it **owns**. The tickets are built by several agents at once (`docs/agents/parallel-runs.md`), so the breakdown is judged by its **collisions** as much as by its slices.

- A **seam** is a file every new thing of one kind must change: a list of source kinds, `validate`, a generated schema, a contract test, a guide, `compose.yaml`, the spec's migration.
- A **collision** is two tickets that can be open at once changing the same seam. Each one costs a merge by hand and a full run, and the merged code is read by nobody who wrote it.
- A **slot** is a ticket's own place in a seam, made before the ticket starts.

## 1. Gather

Read the spec file whole, `GLOSSARY.md`, and each ADR the spec names. Read `docs/agents/issue-tracker.md` and `docs/agents/triage-labels.md` for how issues are published.

## 2. Map the seams

For each kind of thing the spec adds (a source kind, a format, a strategy, a command, an error code, a column of scoot's records, a test container, a guide section), find the commit that added the last one of that kind and list every file it changed (`git log --stat`). Those files are the seams for that kind.

Done when a table holds every seam, and beside each the things of the spec that will change it.

## 3. Draft the slices

- Each slice cuts a narrow, complete path through every layer, and is demoable or verifiable alone.
- Each fits one fresh context window.
- The first slice is the **tracer**: the thinnest path through every seam. It is built alone, and everything after is cut from it.
- A piece the owner reads before the next starts is a **checkpoint**, and names its proof.

## 4. Remove the collisions

Walk every frontier the blocking edges allow: each set of tickets that could be open together. For each seam two of them would change, take the first of these that fits:

1. **A slot ticket.** One early ticket makes every slot the spec already decides: each new kind's entry in each list, refused as not yet built; each heading in each guide; every column of the migration; every code in the contract test; every container the spec pins. Later tickets fill their own slot, and put their code and tests in files of their own.
2. **A deeper seam.** A prefactor ticket turns the list into one where each case comes from a file of its own.
3. **A collision edge.** One ticket blocks the other, and the edge is marked as a collision, apart from a dependency.

The spec has one migration, and one ticket owns it. A column another ticket needs is in that ticket, or in the slot ticket.

Done when no two tickets that can be open together change the same file, a slot of their own aside. Count the tickets of the widest frontier: more than four is no gain (`docs/agents/parallel-runs.md`).

## 5. Find the owner's calls

For each slice, list the behaviour an author or an operator will meet that the spec leaves open: a default, a wording, what happens to rows, what a flag does on a pipeline it was not made for. Put each to the owner in step 6. A call found now costs one line; found by an implementer it is made quietly or stalls a run.

## 6. Quiz the owner

Present the seam table, then the tickets as a numbered list. For each:

- **Title**
- **Blocked by**, each edge marked dependency or collision
- **What it delivers**
- **Owns**: its packages and guide sections, and the slots it fills
- **Owner's calls**, each with your recommendation

Ask whether the granularity is right, whether each edge truly gates, and for an answer to each call. Iterate until the owner approves.

## 7. Publish

One GitHub issue per ticket, blockers first, each a sub-issue of the spec's issue, with native blocked-by edges and the label `ready-for-agent`. Leave the spec's issue as it is.

```markdown
## Parent

#<spec>, [the spec](<link to the spec file>). Section numbers below are the spec's.

## What to build

The end-to-end behaviour this ticket makes work, from the user's side.

## Owns

The packages and guide sections that are this ticket's, and the slots it fills. Everything else is another ticket's.

## Acceptance criteria

- [ ] ...
- [ ] The authoring or operations guide gains the lines for every key or command this ticket adds

## Decided by the owner

Each call from step 5 with its answer. Omit when there are none.

## Proof

For a checkpoint: what the owner reads, and the command that produces it. Omit otherwise.
```

Name packages and sections in `Owns`; leave file paths and code out of the rest, since they go stale.
