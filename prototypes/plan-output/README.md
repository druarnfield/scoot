# PROTOTYPE: what `scoot plan` prints

Throwaway. Answers the wayfinder ticket "What plan prints" (#34). Nothing here is real output;
every file is hand-written sample text for the same made-up selection of nine pipelines.

Three structurally different layouts, plus a JSON sketch:

    sh prototypes/plan-output/show.sh a     # one block per pipeline, in name order
    sh prototypes/plan-output/show.sh b     # one line per pipeline, then details only where needed
    sh prototypes/plan-output/show.sh c     # grouped by what a reviewer must do
    sh prototypes/plan-output/show.sh json  # machine-readable sketch

Assumptions shared by all three (each is a question for the ticket, not a decision):

- plan reads metadata only: the source's column metadata, the live target table, `_scoot.targets`.
  It reads no source rows, so it shows no extract row counts and cannot run the pre-write check.
- the target's current row count comes from table metadata (cheap), to show what a discard loses.
- exit 0: every selected pipeline would run. exit 1: at least one would fail. exit 2: plan could
  not be worked out at all (invalid project, no connection).
