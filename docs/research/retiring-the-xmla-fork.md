# What in the repo changes when the forked xmla extension is retired

Answers issue #121 on map #96. Read at `origin/main` commit `accfeb9`.

Three labels are used throughout. **Verified** means I read the file and cite path and line. **Inference** is my reading of what follows from that. **Not found** is something I looked for and did not find. Nothing here was run, built or tested; this is a reading of files only.

## The finding that shapes everything else

**Verified: the repo never builds, fetches, installs or loads the `xmla` extension, and sets no unsigned-extension option.** What I searched and read:

- `grep -rniE 'xmla|ssas|unsigned|hugr|dax|mdx|fork'` over the whole tree (excluding `.git`), then each hit read in context. Hits are in docs and `infra/ssas-vm/` only. No hit in `Dockerfile`, `Makefile`, `compose.yaml`, `scripts/`, `.github/workflows/`, `cmd/`, `internal/`, `schemas/`, `README.md` or `GLOSSARY.md`.
- `internal/engine/extensions.lock` lists two extensions, `mssql` and `oracle_scanner`, and nothing else.
- The `Dockerfile` header says the extensions are "installed now, never at run time" and pins them in `extensions.lock`; the `extensions-install` stage runs `INSTALL ... FROM community` for each lock line (`Dockerfile` lines 4 to 40, `internal/duck/duck.go` line 199). It builds no extension from source and copies none in from the fork.
- `internal/duck/duck.go` lines 121 to 126 turn auto-install and auto-load off. `grep -rn allow_unsigned` finds nothing in code; `docs/maintainers/step-1-build-notes.md` line 7 says `allow_unsigned_extensions` stays off.
- `Makefile` (`extensions`, `test`, `image` targets), `scripts/build-image.sh`, `scripts/extension-archive.sh` and both workflows handle only what the lock names.

So the answer to the ticket's point 3 is: **the image build stops doing nothing, because it never did any of it.** The fork was a plan in `docs/project-foundations.md`, never wired in. Map #96's own line "which scoot never loads" is correct.

Consequence (inference): retiring the fork changes no code, no Dockerfile, no Makefile target and no workflow. Everything below is prose, plus two things that do not exist yet (the parity harness, and the SSAS code that will replace the plan).

Not found: the fork's own build lives in `druarnfield/xmla-extension`, outside this repo. I did not read that repo, so what "deleting the fork's build" means there (archive, delete, or leave a tag) is for the owner; it is not an edit in this repo.

## Inventory

### README and GLOSSARY

| Where | Says now | Action |
|---|---|---|
| `README.md` | Verified: no mention of SSAS, XMLA or the fork. Line 46 says `scoot --version` prints "the engine, DuckDB and extension versions". | Leave. Still true: the XMLA client is not an extension, so SSAS adds no extension version to that output (inference). If the SSAS spec adds a source type list to the README, that is the spec's own change, not retirement. |
| `GLOSSARY.md` | Verified: no mention of the fork. Line 138 defines **Image** as engine plus DuckDB plus "the extensions it was built with". | Leave. True without the fork. |

### `docs/project-foundations.md`

This is the one file with real fork content. It is a foundation document, written before step 1; it is a historical record in part. Inference: do not rewrite sections 3 and 7 (findings and open questions as they stood); add a pointer note and update the few present-tense statements.

| Line | Says now | Action | When |
|---|---|---|---|
| 24 | Initial sources include SSAS | Leave | |
| 51 to 56 | Table of research repos, including `druarnfield/xmla-extension` branch `claude/chunked-execute`, "our fork" | Leave as history. Add a "superseded" note after the table | Spec published |
| 78 | "SSAS over XMLA from Linux ... needs our fork" | Leave as a recorded finding. The note above covers it | Spec published |
| 112 to 175 (section 3.4) | Full account of the fork: timings, what it changes, `xmla_execute` chunking, `xmla_run_log`, "Facts scoot must design around" including "The fork is unsigned, so DuckDB must start with unsigned extensions allowed" (160) and "`xmla` is not published for v2.0.1" (173, 175) | Leave as history; it is the evidence the Go client is checked against (parity). Add one note at the top of 3.4: the SSAS source is specified on a pure-Go XMLA client, see the spec issue and ADR 0010; the unsigned-extension and built-from-source facts no longer apply to scoot. Do not delete: the fork's recorded numbers are the parity baseline until retirement | Note: spec published. Any deletion: after retirement, and I would still keep it |
| 156 | "Read [TOOL-INTERFACE.md] before designing the SSAS source" | Leave; the note above says the design is done | Spec published |
| 168 | "Untested for SSAS: Kerberos, a Multidimensional database, ... several GB ... Windows client ... dropped connection" | Leave. These are the items the acceptance bar carries (map #96); the note can say which tickets settled them | |
| 203 to 219 | "There is no native Windows engine. A Windows build of DuckDB plus every extension (above all the xmla fork and its authentication libraries) was considered and dropped." (219) | Leave: it is a dropped alternative, and map #96 lists it out of scope. The reason holds for `mssql` and `oracle_scanner` still (inference) | |
| 268 | Diagram box "extensions + xmla fork" | Rewrite if the diagram is kept current; otherwise leave under the note. Inference: leave, since the file is dated design context | After retirement if at all |
| 378 | "including failed SSAS chunks" retries | Leave. ADR 0011 already decides chunks are retried in place | |
| 445 to 449 (S4) | Spike question asks that the binary load "the unsigned fork" and read `xmla_run_log` from two connections | Leave as history; step 1 closed it without the fork (see above). Note that S4's xmla parts are dropped | Spec published |
| 465 | SSAS checks carried over (Kerberos, Multidimensional, several GB, Windows client, dropped connection) | Leave; carried by the spec's acceptance bar | |
| 493 | "Extension supply chain. Building, versioning and storing the xmla fork; whether to offer the speed fix upstream ..." | Mark closed for xmla: no fork supply chain exists once the client replaces it. The DuckDB-version coupling question stays for `mssql` and `oracle_scanner` | Spec published for the note; the "offer upstream" question is moot at retirement |
| 497 | "SSAS cannot run in a Linux container, so it needs a different approach" | Leave; answered by #107 and `infra/ssas-vm/` | |
| 503, 505 | Risks: "`mssql` and `xmla` both describe themselves as early", "Maintaining a fork ... ours to build and fix" | Strike the xmla half and the fork-maintenance row, or note them resolved. Trade-off: the fork risk is replaced by a new one, maintaining a Go client, which belongs in the spec | At retirement (the fork is maintained until then) |
| 516 | Build order step 4: "SSAS with chunking, using the interface already written" | The interface is no longer the fork's `TOOL-INTERFACE.md`. Rewrite to point at the spec | Spec published |
| 549 to 551 | Reference table rows for `HANDOVER.md`, `TOOL-INTERFACE.md`, the chunked-queries plan | Leave as history; add "superseded by the SSAS spec" | |

Verified: `docs/plans/` and `spikes/` do not exist in this repo (`ls` fails), so rows 549 to 551 and others point at the research repos, not at files here.

### ADRs

ADRs are not rewritten after the fact. Verified status of each:

| ADR | Fork or extension content | Action |
|---|---|---|
| 0001, 0002 (both), 0003, 0004, 0005, 0006, 0007 (json contract) | None found by search | None |
| `0007-extensions-are-installed-when-the-image-is-built.md` | Verified: about `mssql` and `oracle_scanner` only. Its mechanism (community-signed, installed by name) is not what an unsigned fork needed. | None. It is the reason the fork could not have been loaded by this build path: the fork is unsigned and not in the community repository (inference from the ADR text and the project-foundations "built from source" line). That is worth one sentence in the SSAS spec, not an edit here. |
| `0008-extracts-are-read-through-a-generated-query.md` | Verified: line 7 already scopes it: "An SSAS source has no extension and no catalog". | None. #103's resolution said it would gain this paragraph, and it has. |
| `0009-scoot-runs-with-async-preemption-off.md` | Verified: already amended for the XMLA client's row reader (Consequences). Its body is about the `mssql` extension. | None |
| `0010-ssas-rows-reach-duckdb-through-a-go-table-function.md` | Verified: line 18 compares to "the fork's weaknesses". Written as the replacement. | None. It is the record that the fork is replaced; no supersession needed. |
| `0011-a-chunked-extract-is-one-statement-per-chunk.md` | Verified: line 9, "The forked extension could skip a failed chunk". | None |

Inference: **no ADR needs a superseding note or a new ADR for retirement.** Retirement is an operational event, not a decision with consequences to record; the decisions (ADRs 0008 to 0011) were already made. A new ADR would be warranted only if the owner decides to keep the fork past parity, or to offer the fork's fixes upstream.

Not asked but noticed: two pairs of ADR files share a number (`0002-*` twice, `0007-*` twice). Unrelated to the fork; flagged only because ADR 0010 cites "ADRs 0002 and 0008" and 0002 is ambiguous.

### Build, CI, scripts, compose

Verified none of these mention the fork (searched; see above). Rows kept for completeness:

| File | Content | Action |
|---|---|---|
| `Dockerfile` | Builds the `mssql` and `oracle_scanner` set from `extensions.lock`; no xmla stage | None |
| `Makefile` | `extensions` and `test-image` targets for the lock | None |
| `.github/workflows/pull-request.yml`, `release.yml` | `make test-image`; release attaches the extension archive | None. The archive holds only locked extensions, so the XMLA client does not touch it. |
| `scripts/*.sh`, `compose.yaml`, `.dockerignore` | No xmla | None |

One thing that must change **to add** the SSAS source, not to retire the fork (inference, from `docs/maintainers/step-1-build-notes.md` line 11 and `.dockerignore`): the image build reads only `go.mod`, `go.sum`, `cmd/` and `internal/`. `internal/xmla` is under `internal/`, so it is copied by the existing `COPY internal/ internal/` (`Dockerfile`, build stage). A pure-Go package adds nothing to the image beyond the binary. The `internal/imports_test.go` access rules (lines 26 and 68 name `duck`, `mssql`, `oracle`) will need an entry for the new package and the engine package that owns the table function; that is the spec's job.

CI addition that retirement later deletes: the spec adds a Windows-runner workflow and the VM parity harness (#107). **They do not exist yet**, so there is nothing to delete today. Per #107, the harness and the fork's build are deleted together once the owner calls it.

### Agent docs, `infra/`, step 1 spec

| Where | Says now | Action |
|---|---|---|
| `docs/agents/ssas-vm.md`, `infra/ssas-vm/README.md` | Verified: the VM exists "for the XMLA client's tests"; no mention of the fork. | Leave through retirement. The VM stays: it serves the live suite after parity (#107: one live suite for runner and VM). Inference: when the harness is deleted, the sentence in `ssas-vm.md` should not need changing, since it says "the XMLA client's tests". Check it then. |
| `CLAUDE.md` | SSAS test VM section | Leave |
| `docs/specs/step-1-engine-cli.md` line 828 | "Build-order steps 2 to 6: ... SSAS ..." as out of scope | Leave. Verified: the step 1 spec has no other SSAS content. |
| `docs/specs/step-1-engine-cli.md` extension-wide statements (users stories 48, 50, 52; "Built on ... `mssql` ... and `oracle_scanner`", line 84; section 16) | Describe the lock and extension checks | Leave. Nothing assumed an xmla extension. Checked #65's body for xmla, ssas, unsigned, fork: no hit beyond the extension lock for `mssql` and `oracle_scanner`. |
| `docs/maintainers/step-1-build-notes.md` line 7 | "`allow_unsigned_extensions` stays off." | Leave. Stays true after retirement and was true before. |

### Go code and tests

Verified: no occurrence of `xmla`, `ssas`, `unsigned` or the fork in any `.go` file. `internal/duck/duck.go` loads extensions only by name from the lock's directory. `internal/engine/lock.go` embeds the lock. Tests reference `mssql` and `oracle_scanner` only (`internal/duck/duck_test.go`, `internal/engine/engine_test.go`, `internal/engine/local/*_test.go`, `internal/testdb/testdb.go`). **No code or test changes at retirement.**

## What can change when the spec is published, and what must wait

**When the SSAS spec is published (all prose, safe because the fork stays buildable and its numbers are still the baseline):**

- Add a "superseded" note to `docs/project-foundations.md` section 3.4 and to the reference table (lines 51 to 56, 549 to 551), and rewrite build-order step 4 (line 516) and the S4 spike entry (445 to 449) to point at the spec.
- Mark the "extension supply chain" open question (493) closed for xmla.
- Update `internal/imports_test.go` and the new packages as part of the SSAS build, not as retirement.

**At retirement (the owner's call, per #107's "Retiring the fork"):**

- Delete the parity harness and the fork's build together (the fork's build is in `druarnfield/xmla-extension`, outside this repo; the harness does not exist yet).
- Strike the xmla half of the risk rows at `docs/project-foundations.md` 503 and 505 and decide whether to refresh the diagram label (268).
- Remove from the spec issue the parity acceptance item, since it can no longer be run once the fork's build is gone.
- Keep: section 3.4's numbers as history, the Azure VM and its docs, the live suite.

What must **not** change before retirement: section 3.4's facts and timings. They are what parity is judged against.

## Passed to other tickets (inference)

- **#107**: states the retirement conditions but never says what is deleted in this repo; the answer is that the only repo-side change is prose in `docs/project-foundations.md`, because nothing builds the fork here. #107 should not be read as implying a Dockerfile or workflow edit.
- **#103 / ADR 0010**: no change needed. 0010 and 0008 already carry the "no extension" wording.
- The "retiring the fork" section of the spec issue can be much shorter than the ticket expected.

## Checklist for the spec issue's "retiring the fork" section

Gate (from #107, unchanged): the owner calls it once the parity harness passes on the VM for the fixed query set over both sample databases, the owner has run the same harness against a real server and it passed, and the several-GB and dropped-connection checks pass on the VM.

Nothing in this repo builds, fetches or loads the `xmla` extension, so there is no Dockerfile, Makefile, workflow, lock or Go change.

When the spec is published:

- [ ] `docs/project-foundations.md` section 3.4: add a note that the SSAS source is specified on the XMLA client (ADR 0010) and that the unsigned-extension and build-from-source facts no longer apply. Keep the section as history.
- [ ] `docs/project-foundations.md` lines 51 to 56 and 549 to 551: mark the fork repo and `TOOL-INTERFACE.md` rows superseded by the spec.
- [ ] `docs/project-foundations.md` line 516: build-order step 4 points at the spec, not "the interface already written".
- [ ] `docs/project-foundations.md` lines 445 to 449 (S4): note the xmla and `xmla_run_log` parts are dropped.
- [ ] `docs/project-foundations.md` line 493: close the xmla part of "Extension supply chain".
- [ ] Add the new packages to the import rules in `internal/imports_test.go`.
- [ ] No ADR is written or amended for retirement. ADRs 0008 to 0011 already say it.

At retirement:

- [ ] Delete the parity harness and the fork's build together (the fork's build is in `druarnfield/xmla-extension`).
- [ ] `docs/project-foundations.md` lines 503 and 505: remove the xmla half of the experimental-extension risk and the fork-maintenance row.
- [ ] `docs/project-foundations.md` line 268: relabel "extensions + xmla fork" if the diagram is kept current.
- [ ] Re-read `docs/agents/ssas-vm.md` and `infra/ssas-vm/README.md` for any mention of parity or the fork. None today.
- [ ] Keep the Azure VM, its docs and the live suite; they outlive the fork.

Not found, to settle with the owner: where the parity harness will live and how it is invoked (not in the repo yet); whether the fork repo is archived or deleted.
