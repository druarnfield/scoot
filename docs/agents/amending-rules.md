# Amending a rule

A **rule** is anything the repo holds you to: a test of `./internal` that enforces a convention (the glossary's words, the import rules, made-up names), an ADR, a `GLOSSARY.md` entry, a line of `CLAUDE.md` or of a doc under `docs/agents/`, a spec.

Asking the owner for an **amendment** is ordinary work here. A rule that no longer fits is a finding, and the owner wants it.

## When to ask

Ask when either holds:

- two honest attempts to fit the rule have failed;
- fitting the rule makes the result worse: a name nobody would guess, a copy of code the rule keeps you from sharing, a test bent to pass.

A rule that is only inconvenient is followed.

## The request

Write these six lines. Each is short, and each is answered from the repo, by reading:

1. **The rule,** and where it lives (file and line, or the test's name).
2. **Why it exists.** Read its ADR, the commit that added it (`git log -S`, `git blame`) and the issue or pull request behind that commit. Give the reason in one sentence with where you found it, or write `reason not found` and where you looked.
3. **The case it does not fit,** concretely: the code, the name, the file.
4. **What else rests on it.** Other tests, documents and code that assume the rule (`grep` for its words and for the test's helper). An empty answer is stated as such.
5. **The proposal,** one of: amend the rule; add one named exception; keep the rule and take the workaround.
6. **What you are doing meanwhile** (see below).

Line 2 is the one that decides. A rule with a reason you found is argued against that reason. A rule whose reason cannot be found is itself worth the owner's time.

## Where it goes

- **Working with the owner in a session:** ask them directly, with the six lines.
- **An implementer in a parallel run:** a section `## Rule amendments` in your report, one request each. The orchestrator takes it to the owner.
- **Nobody to ask:** a GitHub issue titled `Amend: <the rule>`, labelled `needs-triage`, holding the six lines.

## Meanwhile

Carry on. Take the workaround that follows the rule as it stands, mark the place with a comment that names the request, and finish the task. The amendment is decided apart from the task, and the workaround is undone when it is granted.

Stop and wait only when no workaround follows the rule.

## Who changes what

The owner approves every amendment before the rule changes. Once approved:

| The rule lives in | How it is amended |
|---|---|
| A test that enforces a convention | The test and the convention's document change in one commit, whose message gives the reason |
| An ADR | A dated addition, marked *Added <date>, decided with the owner (#n)*: in the bullet of the decision it qualifies, or under a heading of its own below the decision when it stands apart. The decision's earlier words stay |
| `GLOSSARY.md` | The entry changes, with the test that enforces it |
| `CLAUDE.md`, `docs/agents/` | The line changes; the commit message gives the reason |
| A spec | The owner edits it, or says in so many words that you may |

One case needs no request: recording in a document a decision the owner has already made in this session or run. Make the edit, and list it in your report under `## Rule amendments` as `recorded`, with the owner's words.

## Rules this does not reach

These stay as written until the owner changes them, and no request is made for them: the limits on the Azure servers and their credentials (`docs/agents/dev-servers.md`, `docs/agents/ssas-vm.md`), and what an agent may never do in each doc under `docs/agents/`.
