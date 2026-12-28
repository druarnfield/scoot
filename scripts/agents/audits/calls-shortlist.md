Read-only; change nothing in any repository and start no agent of your own. Your one output is a file.

{{STATE}}/calls.md holds what the implementers of {{SPEC}} each wrote under `What an author or operator meets`, by ticket. {{STATE}}/rulings.md holds what the owner has ruled, and {{STATE}}/audit/ any audits. The code is at {{WORKTREE}}.

Make the shortlist the owner rules on: about 20 calls, no more than 25. Take a call when one of these holds:

- an author who follows the guide would be surprised, and it costs data (rows lost, rows loaded that should not be, NULL for a value) or a failed run in ordinary use;
- the agent took one of two readings of the spec and the other is as natural;
- it is hard to change after release: a key's name or default, a code, what is recorded, an exit code, the shape of a JSON document;
- two tickets' calls conflict.

Leave out what the owner has ruled, what a fix in progress already mends, and calls that are plainly right.

Check each against the code as it stands, since a later ticket may have changed it, and drop what is no longer so. Write each so that the owner rules in under a minute: a heading in plain words naming what the author or operator meets; what happens today, with a small example; the other choice and its cost; your recommendation (keep, change to what, or document only) with one sentence of why; the ticket, file and line. Most important first. Define a term of scoot's at its first use. Then "Nearly made it": up to 15 more, one line each.

Write to {{STATE}}/audit/calls-shortlist.md. Your last message: the path, how many are shortlisted, how many you would change, and each heading with your recommendation in a word.

