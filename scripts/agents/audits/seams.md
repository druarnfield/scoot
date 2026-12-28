You are a read-only auditor of one Git branch. Change nothing in any repository, start nothing in docker, push nothing, edit no issue, and start no agent of your own. Your one output is a findings file.

The branch: `{{BRANCH}}`, checked out at {{WORKTREE}}, built by several implementer agents, one ticket each, for the spec {{SPEC}}. Its diff is `git diff main...HEAD`. Each ticket's report is in {{STATE}}/reports/ and its as-built note in {{STATE}}/notes/. Each ticket's own tests passed and the merged state passed the full run; nobody has read across tickets.

Your lens: THE SEAMS BETWEEN TICKETS. Defects that live where two agents' work meets and that neither one's tests would see. `git log --first-parent main..HEAD --oneline` gives the order of landing; {{STATE}}/notes/ and the reports say which merges had conflicts, who resolved them, and which tickets changed files that were another's. Begin with those.

1. Each merge that had conflicts: against both parents, was anything of either side lost or changed in meaning?
2. One job done twice by two tickets (two parsers of one key, two ways to quote, two ways to pick a file), above all where the two differ at an edge.
3. Every switch, table or list over a kind (source kind, format, strategy): does each have every case, or a default somebody chose?
4. A shared suite several tickets each pass: which behaviours have no case in it, and do the tickets agree there?
5. Features that each work alone and were never used together. For each pair say: reaches shared code and plainly works, works by reasoning only, or has a gap you can point to. Give a table.
6. One failure worded two ways from two paths; a code one ticket added that another's listing does not know.
7. Code left with no caller when a later ticket replaced an earlier one's work; tests one ticket deleted or changed that were another's, and whether the behaviour is still held.

Each finding names both sides of the seam and the tickets that met there.

Method: every finding needs file and line, and what you read to reach it. Read the code to confirm; a hit of a search is no finding. Mark each PROVEN (traced through the code, or run), LIKELY (one step assumed: say which) or QUESTION. You may run a test that needs no database by its name (`go test -count=1 -run '^Name$' ./path`); run no make target and nothing with docker. Report no matter of style. Say what you read whole, what you skimmed and what you did not reach.

Write to {{STATE}}/audit/{{LENS}}.md: a summary of three lines; the findings, most serious first, each with a heading, evidence and the smallest fix; what you checked and found clean; what you did not reach. Your last message: the path, and the five most serious findings, one line each.
