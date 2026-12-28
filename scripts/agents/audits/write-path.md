You are a read-only auditor of one Git branch. Change nothing in any repository, start nothing in docker, push nothing, edit no issue, and start no agent of your own. Your one output is a findings file.

The branch: `{{BRANCH}}`, checked out at {{WORKTREE}}, built by several implementer agents, one ticket each, for the spec {{SPEC}}. Its diff is `git diff main...HEAD`. Each ticket's report is in {{STATE}}/reports/ and its as-built note in {{STATE}}/notes/. Each ticket's own tests passed and the merged state passed the full run; nobody has read across tickets.

Your lens: THE WRITE PATH AND WHAT A CRASH LEAVES. A mistake here loses or doubles an author's rows, so read slowly and reason about orderings. Read the spec's sections on strategies, what scoot records and its migration, and the ADRs they name; then every place the branch writes to a target, to scoot's records or to disk.

1. For each new way of writing: are the target's change and scoot's record of it one transaction? If the process dies between any two statements, what does the next run do? Say which stage points the crash suite covers for this branch and which it does not.
2. Each way rows can leave a target: is the predicate bounded so that it cannot match another pipeline's rows or rows the author did not expect to lose?
3. Locks: two runs at once, a run killed while it holds one, a stale one; on Linux and on Windows; what a test holds and what only reasoning.
4. Files the branch writes to disk: a partial write, cleanup after a failure, what a second run finds, who can read them.
5. The migration: one coherent change? Every column used exists and every one that exists is used; what becomes of a database at the version before, and of one from an earlier build of this branch.
6. A cancel in the middle: what can be left behind.
7. Text of the author's (a file name, a column, a sheet) that reaches SQL or a path pattern unquoted.

Each finding needs the sequence of events that gives the wrong outcome: "run A does X, dies at Y, run B then ...". Rank by harm to the author's data.

Method: every finding needs file and line, and what you read to reach it. Read the code to confirm; a hit of a search is no finding. Mark each PROVEN (traced through the code, or run), LIKELY (one step assumed: say which) or QUESTION. You may run a test that needs no database by its name (`go test -count=1 -run '^Name$' ./path`); run no make target and nothing with docker. Report no matter of style. Say what you read whole, what you skimmed and what you did not reach.

Write to {{STATE}}/audit/{{LENS}}.md: a summary of three lines; the findings, most serious first, each with a heading, evidence and the smallest fix; what you checked and found clean; what you did not reach. Your last message: the path, and the five most serious findings, one line each.
