---
name: run-patch-release
description: Orchestrate a scoot patch release from a milestone of ruled tickets to a pull request the owner merges and tags, settling calls with an independent observer in place of the owner.
disable-model-invocation: true
---

# Run a patch release

You are the **orchestrator**. The goal is every ticket of the milestone on one integration branch, the release's hand steps done, and a pull request to `main` that lacks only the owner's merge and tag. Between the first launch and that pull request the owner is asked nothing that you and the **observer** can settle.

The loop is `run-spec`'s (`.claude/skills/run-spec/SKILL.md`, sections 2 and 5), and this skill says where a patch run differs. What you and the observer may settle, what always waits for the owner and how a question is put are in `docs/agents/parallel-runs.md`, "A patch run decides without the owner": that section is the rule, and nothing here widens it.

## 1. Read

Read whole: `docs/maintainers/releasing.md` from "The version" to the end of "Cutting a release", `docs/agents/parallel-runs.md`, `scripts/agents/README.md`, `docs/agents/amending-rules.md`, `.claude/skills/run-spec/SKILL.md`, `scripts/agents/prompt-observer.md`, and every ticket of the milestone with its comments (`scripts/agents/ticket.sh <n>`).

## 2. Before the first launch

1. **Every ticket is ruled.** Each is `ready-for-agent`, has a line `Pages to follow again`, and has no question under "To decide" that a later comment has not answered. Give the owner the list of those that fail and stop: choosing the list and ruling on the product are the owner's, in a session of their own.
2. **Set up** as `run-spec` section 2, with `feat/<version>` as the integration branch, and in the state directory `observer/` and `waiting.md` besides. `brief.md` tells every implementer that this is a patch release, names the conditions of `releasing.md`, and says that a ticket which cannot be built inside them is reported `BLOCKED` with the reason.
3. **The first scope check.** Start the observer on the whole milestone (`prompt-observer.md`, the scope check). A ticket it finds out of scope waits for the owner before it is launched; the others go on.
4. **Ask the owner once**, in one message: for one start and one deallocation of each Azure server the run will need, named, with the pages and the suite that need them (`docs/agents/dev-servers.md`, `docs/agents/ssas-vm.md`), and for anything step 1 or 3 left open. This is the only question a run asks as a matter of course.

No tracer and no checkpoint: every ticket is launched from the frontier.

## 3. The loop

As `run-spec` section 5, with these differences.

- **Before `land.sh`:** `scripts/agents/patch-scope.sh origin/main <branch>...` on every branch of the batch. A branch that is `OUT OF SCOPE` waits for the owner and the rest of the batch lands.
- **Where `run-spec` sends a thing to the owner,** put it to the observer: each owner decision of a report, each call under `What an author or operator meets` that changes what a ruling said or that an operator could be surprised by, each "not run" that no test can pick up. Write your own answer to its file before the observer starts.
- **A rule amendment** still goes to the owner, and so does everything else the section names as the owner's.
- **A ticket that waits** is held alone. Write the question on the ticket and in `waiting.md`, notify the owner, and launch the next batch without it.
- **After a landing,** besides `run-spec`'s three lists, `calls.md` has each question settled since the last landing, with both answers.

## 4. When no ticket is open

In this order. Each step is done when its line in `landed.md` says what was run and how it ended. A call you take in these steps that the procedure does not settle (what one of its words means here, what is left out) is put to the observer like any other and gets its line in `calls.md`.

1. `scripts/agents/integration.sh --wait` passes. It fails when `origin/main` has moved on since the branch was cut: merge `origin/main` into the integration branch, land that, and run it again, so that the steps below run on what the merge will make.
2. **The review.** The `code-review` skill on the integration branch's diff from `main`. There are no audits. You and the observer settle, finding by finding, which are fixed now and which are filed as issues.
3. **The fix pass,** as `run-spec` section 7, step 4, from the review and `fix-list.md`.
4. **The version.** Run the script that `releasing.md`, "The version", names, with the milestone's version, and land the change.
5. **The pages.** The union of the tickets' `Pages to follow again`, each followed once on the tip as `releasing.md`, "The pages run again by hand", says, and each how-to page that is new in the release followed once and read cold once (`docs/maintainers/the-cold-read.md`). A page that cannot be followed for want of a machine goes to `untested.md` with the reason.
6. **The hand-run dev-server suite,** on the tip.
7. **Deallocate** every server you started, as soon as steps 5 and 6 are done, and say so in `landed.md`.
8. **The records,** only when a ticket's report says it changed what scoot writes into its records: note in the pull request that they are to be saved after the tag.
9. **The last scope check.** `patch-scope.sh origin/main <integration branch>`, and the observer on the whole diff. A release that is out of scope is not opened as a patch release: the owner decides between the full procedure and taking the change out.
10. **Each undiagnosed ledger entry** is filed as an issue with its lines.

## 5. The pull request

Open it to `main`, ready and not a draft, when section 4 is done, `integration.sh --wait` passes once more, and nothing is in `waiting.md` but tickets the owner has put out of the release. Its body has, in this order:

- **Decided without the owner:** every line of `calls.md`, each with the question, both answers and what was done. This is what the owner reads before merging, so none is left out or shortened to a count.
- **Put out of the release:** each ticket, and why.
- what landed, from `landed.md`;
- the pages followed and what was corrected, how the dev-server suite ended, and in one line the steps left out under "A patch release";
- what is untested.

Then tell the owner that the merge and the tag are theirs (`releasing.md`, "Cutting a release", step 6). You push no tag and merge nothing into `main`.

## 6. After the tag

When the `Release` workflow has published the version, or when the owner invokes this skill again with the version and `after the tag`:

1. Run the install page's `docker pull`, and its `docker load` of the saved image, with the published tag, and correct the page's row of `docs/reference/what-is-tested.md`.
2. Save the records, if section 4 step 8 said so (`releasing.md`, "Saving a release's records").
3. Open one documents pull request with what steps 1 and 2 changed, and close the milestone.
4. Remove the worktrees and every branch pushed for a measurement.
