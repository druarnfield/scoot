# Comment-preserving rewrite of YAML versus TOML in Go

Research for [issue #8](https://github.com/druarnfield/scoot/issues/8). Status as of 2026-12-17.

This note reports facts and trade-offs. It does not choose a format; that belongs to a later ticket.

## Question

Which Go libraries can read a YAML or TOML file, change a value, and write it back while keeping comments, key order and formatting from hand edits? For each: known losses, maintenance status, strict decoding with unknown-key errors and line numbers, and JSON Schema tooling for editor autocomplete.

## Summary

| | Round trip with no edit | Comments | Key order | Maintenance | Unknown-key errors |
|---|---|---|---|---|---|
| `go.yaml.in/yaml/v4` (Node) | Reformats: blank lines dropped, indentation and alignment normalised, long lines wrapped at 80 by default | Kept in every case tested | Kept | Active; v4.0.0 stable 2026-11-04 | All unknown keys, with line numbers |
| `go.yaml.in/yaml/v3` (Node) | Same reformatting as v4, no wrapping | Kept | Kept | Frozen; security fixes only | All unknown keys, with line numbers |
| `github.com/goccy/go-yaml` (AST) | Keeps blank lines and indentation; normalises alignment spaces | Mostly kept; **dropped a comment inside a multi-line flow sequence**; path replace drops the line comment unless copied by hand | Kept | No commit since 2026-04-07; 137 open PRs | First error only, with line, column and source excerpt |
| `pelletier/go-toml/v2` `unstable/edit` | **Byte-for-byte identical** | Kept | Kept | Library active to July 2026; **`unstable/edit` is not in any tagged release** and has no compatibility guarantee | All unknown keys, with row, column and source excerpt |
| `github.com/creachadair/tomledit` | Reformats: alignment, array indentation, some blank lines | Kept | Kept | Active, v0.0.29; README says not production ready | None (no decoding) |
| `BurntSushi/toml` | Not possible; struct encode only | Lost | Struct field order | Maintained, v1.6.0 | Key names only, no line numbers |

"Observed" in this note means I ran it (see [Method](#method)). Everything else is cited from the library's own repository or docs.

## Method

A throwaway Go program (Go 1.27.5, not committed) loaded a commented pipeline file in each format, wrote it back unchanged, then applied the same five edits and wrote it back again. The outputs were compared with `diff`.

Versions tested:

- `go.yaml.in/yaml/v4` v4.0.0
- `go.yaml.in/yaml/v3` v3.0.6
- `github.com/goccy/go-yaml` v1.19.2
- `github.com/pelletier/go-toml/v2` at commit `686c980c4758` (pseudo-version `v2.4.4-0.20260718201843-686c980c4758`), because the edit package is absent from v2.4.3
- `github.com/creachadair/tomledit` v0.0.29
- `github.com/BurntSushi/toml` v1.6.0

The five edits: change a top-level scalar that has a trailing comment; change a nested scalar; append to a list; change a field in the second element of a list of tables; add a new top-level key.

YAML input (the TOML input mirrors it, with a multi-line array carrying an inner comment):

```yaml
# pipelines/fact_activity.yml
# Owner: finance data team. Do not change grain without asking them.

source: oracle_prod.activity   # the big one
target: 'stg.fact_activity'

strategy: window        # was: full, changed 2026-03
grain:    month_start
lookback: "3 months"

# Fingerprint columns, in priority order
fingerprint_by: [month_start, region, measure_group]

columns:
    - name: activity_id     # primary key
      type: bigint

    # dates arrive as strings from Oracle
    - name: activity_date
      type: date

schedule:
  cron: '0 2 * * *'
  # retries: 5
  retries: 3

description: |
  Monthly activity facts.
  Reloaded with a 3 month lookback.

# end of file
```

A second "stress" file added an anchor and merge key, a multi-line flow sequence with a comment inside, strings longer than 80 characters, a folded scalar and two consecutive blank lines. A third run fed CRLF line endings, since the client runs on Windows (README section 5.10).

## YAML

### `go.yaml.in/yaml` v3 and v4 (the `yaml.Node` API)

**Status.** The original `go-yaml/yaml` repository (import path `gopkg.in/yaml.v3`) is archived; its README opens with "THIS PROJECT IS UNMAINTAINED" ([README](https://github.com/go-yaml/yaml/blob/v3/README.md)). Its last tag is v3.0.1. The YAML organization's fork, [yaml/go-yaml](https://github.com/yaml/go-yaml), is the successor:

| Version | Import path | Status (from the [README](https://github.com/yaml/go-yaml#choose-your-version)) |
|---|---|---|
| v3 | `go.yaml.in/yaml/v3` | "Stable, frozen API; security fixes only" (latest tag v3.0.6) |
| v4 | `go.yaml.in/yaml/v4` | "Stable; active development" ([v4.0.0](https://github.com/yaml/go-yaml/releases/tag/v4.0.0), 2026-11-04) |

The repository had commits two days before this note was written. v4 keeps `Unmarshal`/`Marshal` and adds `Load`/`Dump` with options.

**What is documented.** Neither version promises format preservation. The `Node` doc comment says: "although Node offers access into details such as line numbers, columns, and comments, the content when re-encoded will not have its original textual representation preserved" ([pkg.go.dev](https://pkg.go.dev/go.yaml.in/yaml/v4#Node)). The v4 README says node-aware output "retains supported styles and comments; it does not promise byte-for-byte formatting preservation".

**What was observed.** Writing the pipeline file back with no edit (v4 `Load` into a `Node`, then `Dump` with defaults):

```diff
-source: oracle_prod.activity   # the big one
+source: oracle_prod.activity # the big one
 target: 'stg.fact_activity'
-
-strategy: window        # was: full, changed 2026-03
-grain:    month_start
+strategy: window # was: full, changed 2026-03
+grain: month_start
 lookback: "3 months"
-
 # Fingerprint columns, in priority order
 fingerprint_by: [month_start, region, measure_group]
-
 columns:
-    - name: activity_id     # primary key
-      type: bigint
-
-    # dates arrive as strings from Oracle
-    - name: activity_date
-      type: date
-
+- name: activity_id # primary key
+  type: bigint
+# dates arrive as strings from Oracle
+- name: activity_date
+  type: date
 schedule:
```

- Kept: every comment (head, trailing, foot, commented-out key), key order, quote style of each scalar (`'...'`, `"..."`, plain), flow versus block style, the anchor and merge key.
- Lost: **every blank line between keys**, alignment spaces before values and before trailing comments, the author's indentation (rewritten to one global setting; with `WithV3Defaults()` plus `WithIndent(2)` sequences are indented, with v4 defaults they are not).
- A multi-line flow sequence was reflowed with its inner comment kept in an odd place: `fingerprint_by: [month_start, # the grain` then `region, measure_group]` on the next line.
- v4 `Dump` defaults wrap at 80 columns: a long double-quoted `where:` string and a long plain scalar were each split across two lines. `WithLineWidth(-1)` stopped this.
- A folded scalar (`>`) with two lines was rejoined into one line. The value is the same.
- CRLF input came out as LF throughout, and one extra blank line appeared after a comment.
- After the five edits, the only additional differences were the edits themselves. The trailing comment on the edited scalar survived. The new key was placed last, before the end-of-file comment.
- v3 with `SetIndent(2)` and v4 with `WithV3Defaults(), WithIndent(2), WithLineWidth(-1)` produced identical output on the pipeline file.

Open issues on comment handling in the fork include [#34](https://github.com/yaml/go-yaml/issues/34) (comments lost in flow mappings and around document markers), [#384](https://github.com/yaml/go-yaml/issues/384) (comments rearranged) and [#203](https://github.com/yaml/go-yaml/issues/203) (comment on a block scalar key moved to the value).

**Strict decoding (observed).** v3 uses `Decoder.KnownFields(true)`; v4 uses `yaml.Load(data, &v, yaml.WithKnownFields())`. Both report every unknown key with its line, but no column or source excerpt:

```
yaml: construct errors: line 3: field stratgy not found in type main.Pipeline; line 6: field retrys not found in type main.Schedule
```

Type mismatches are reported the same way (`line 4: cannot construct !!str `three` into int`). v4 returns `*LoadErrors`, a list of `*LoadError` values described as carrying location and stage. Duplicate keys are rejected by default in v4.

### `github.com/goccy/go-yaml`

**Status.** A separate implementation, unrelated to go-yaml. Latest release [v1.19.2](https://github.com/goccy/go-yaml/releases/tag/v1.19.2) on 2026-01-08. The last commit on the default branch is dated 2026-04-07, and no pull request has been merged since. There are 182 open issues and 137 open pull requests. The README describes it as "developed as a personal project in my spare time".

**What is documented.** The README lists "Reversible transformation without using the AST for YAML that includes Anchors, Aliases, and Comments" and editing by YAML path (`Path.ReplaceWithReader`, `MergeFromReader`). Parsing with `parser.ParseComments` keeps comments in the AST, and `File.String()` prints it.

**What was observed.** No-edit round trip of the pipeline file:

```diff
-source: oracle_prod.activity   # the big one
+source: oracle_prod.activity # the big one
 target: 'stg.fact_activity'
 
-strategy: window        # was: full, changed 2026-03
-grain:    month_start
+strategy: window # was: full, changed 2026-03
+grain: month_start
 lookback: "3 months"
 ...
 columns:
-    - name: activity_id     # primary key
+    - name: activity_id # primary key
       type: bigint
```

- Kept: blank lines (two consecutive blank lines became one), the author's indentation per block, quote styles, key order, comments in block-style content, the anchor and merge key, long lines.
- Lost: alignment spaces before values and before trailing comments.
- **A comment was silently deleted.** The multi-line flow sequence in the stress file, with `# the grain` after its first element, came back as `fingerprint_by: [month_start, region, measure_group]`. This matches open issues [#608](https://github.com/goccy/go-yaml/issues/608) ("Comments cannot be extracted from Flow-style YAML") and [#903](https://github.com/goccy/go-yaml/issues/903).
- `Path.ReplaceWithReader` on `$.strategy` **dropped the trailing comment** on that line. Two workarounds kept it: mutating the existing `*ast.StringNode` and its token in place, or building a node and copying the old node's comment before `ReplaceWithNode`.
- `MergeFromReader` at `$` appended the new key after the end-of-file comment.
- CRLF input produced spurious blank lines after most comment lines and left carriage returns inside the block scalar. Normalising to LF before parsing would avoid this; that was not tested.
- The struct route with `CommentToMap` and `WithComment` kept comments but lost blank lines, quote styles and flow style.

Fifteen open issues have "comment" in the title, among them [#747](https://github.com/goccy/go-yaml/issues/747) (comments indented deeper than their neighbours are not preserved on save), [#820](https://github.com/goccy/go-yaml/issues/820) (`String()` loses a comment after an empty multi-line value) and [#825](https://github.com/goccy/go-yaml/issues/825) (parser emits invalid YAML when a comment follows a key whose value is on the next line).

**Strict decoding (observed).** `yaml.Strict()` or `yaml.DisallowUnknownField()`. The error has line, column and a source excerpt, which is the best presentation of the YAML options, but only one unknown key was reported for a file with two (the one on line 6, not the earlier one on line 3):

```
[6:3] unknown field "retrys"
   3 | stratgy: window
   4 | schedule:
   5 |   cron: '0 2 * * *'
>  6 |   retrys: 3
         ^
```

Type mismatches are shown the same way with the offending value marked.

## TOML

### `github.com/pelletier/go-toml/v2`

**Status.** Latest release [v2.4.3](https://github.com/pelletier/go-toml/releases/tag/v2.4.3) on 2026-07-05; TOML 1.1 support arrived in v2.4.0. The last commit on the default branch is dated 2026-07-18. The release notes say v2.3.0 was "built largely with the help of AI coding agents" and credit v2.4.0's "reimplementation of the parser, decoder, and encoder" to an AI model.

**Plain `Unmarshal`/`Marshal` (observed).** Decoding into a struct and marshalling back loses all comments, blank lines and quote styles, reorders tables after scalars, and turns the multi-line `"""` string into a single-line escaped string. This is expected; the encoder does not see the source.

**`unstable/edit` (documented).** A document-editing package was merged on 2026-07-11 in [PR #1095](https://github.com/pelletier/go-toml/pull/1095). Its doc comment states that `Bytes` returns the source "byte-for-byte identical to the input except for the parts modified through Set, Delete, SetComment, and SetTrailingComment", and that every mutation is validated so an edit that would produce invalid TOML is rejected. Two caveats, both from the project itself:

- **It is unreleased.** It was merged six days after v2.4.3, and there has been no tag since. `go get` of v2.4.3 does not contain the package (observed). Using it today means pinning a pseudo-version.
- **It is in the `unstable` tree**, which the README says "does not yet follow the backward compatibility guarantees of this library".

Open reports against it: [#1144](https://github.com/pelletier/go-toml/issues/1144) (a `RawMessage` appended inside a new inline-array element is silently written as an integer array), with fixes proposed in open pull requests #1145, #1147, #1158 and #1159, none merged.

**`unstable/edit` (observed).**

- No-edit round trip: output identical to input, byte for byte.
- After the five edits the whole diff was:

```diff
-strategy = "window"        # was: full, changed 2026-03
+strategy = 'watermark'        # was: full, changed 2026-03
 ...
     "region",          # added for the regional split
-    "measure_group",
+    "measure_group", 'site'
 ]
 ...
 """
+enabled = false
 
 [schedule]
 ...
-retries = 3
+retries = 5
 ...
-type = "date"
+type = 'timestamp'
```

- New string values are written single-quoted, so an edited `"window"` became `'watermark'`. Passing `unstable.RawMessage` with the exact text kept double quotes.
- Appending to a multi-line array put the new element on the last element's line rather than its own line. Replacing the whole array with a `RawMessage` gives full control but discards comments inside the array.
- A new top-level key was correctly inserted before the first table header. A key for a table that did not exist created a new `[source]` section at the end of the file.
- `Delete` removed the key together with its head comment and trailing comment, as documented.
- Editing a value inside an inline table changed only that value.
- CRLF input stayed CRLF on every line, including lines the edit added. It was the only library tested that preserved line endings.

**Strict decoding (observed).** `Decoder.DisallowUnknownFields()` returns `*StrictMissingError` holding one `DecodeError` per unknown key, each with `Position()` (row, column), `Key()` and a rendered excerpt:

```
3| stratgy = "window"
 | ~~~~~~~ unknown field
...
6| retrys = 3
 | ~~~~~~ unknown field
```

Type mismatches are a `DecodeError` with the same shape: `row=4 col=11 key=[schedule retries]`, "cannot decode TOML string into struct field main.Schedule.Retries of type int".

### `github.com/creachadair/tomledit`

**Status.** Latest tag v0.0.29; last commit 2026-11-03; ten stars. The [README](https://github.com/creachadair/tomledit) says it will "preserve the complete structure of its input, including declaration order and comments", and also: "This code is a work-in-progress and should not be considered ready for production use." It implements TOML 1.0, does not decode into Go values, and its parser "does not validate the semantics of the resulting document" (duplicate keys and similar are not reported).

**What was observed.** It keeps structure, not layout. No-edit round trip:

```diff
-source = "oracle_prod.activity"   # the big one
+source = "oracle_prod.activity"  # the big one
 target = 'stg.fact_activity'
-
-strategy = "window"        # was: full, changed 2026-03
-grain    = "month_start"
+strategy = "window"  # was: full, changed 2026-03
+grain = "month_start"
 ...
 fingerprint_by = [
-    "month_start",
-    "region",          # added for the regional split
-    "measure_group",
+  "month_start",
+  "region",  # added for the regional split
+  "measure_group",
 ]
```

- Kept: all comments including the one inside the array, key and table order, quote styles, multi-line strings.
- Lost: alignment, array indentation (rewritten to two spaces), some blank lines removed and one added between a key and a following comment.
- Edits are made by assigning to exported struct fields. Replacing a value drops its trailing comment unless the caller copies `Value.Trailer` across.
- CRLF input came out as LF, except inside the multi-line string.

It would need a second library for decoding and validation.

### `github.com/BurntSushi/toml`

**Status.** Latest release [v1.6.0](https://github.com/BurntSushi/toml/releases/tag/v1.6.0) on 2025-12-18; last push 2026-08-18.

**Round trip.** No comment support. The requests are still open after years: [#213](https://github.com/BurntSushi/toml/issues/213) "support round tripping with comments" (2018) and [#75](https://github.com/BurntSushi/toml/issues/75) (2015). Observed: a struct round trip loses all comments and layout, and indents keys under table headers.

**Strict decoding (observed).** There is no strict switch. `MetaData.Undecoded()` returned `[stratgy schedule.retrys]`: all unknown keys, but as key paths without line numbers. A type mismatch gave `toml: line 4 (last key "schedule.retries"): incompatible types: TOML value has type string; destination has type integer`.

### Others

A repository search found three more comment-preserving TOML editors for Go (`dluc/go-toml-edit`, `neongreen/tomlsawyer`, `maurice/toml`). Each has zero stars and one is archived. They were not evaluated.

## JSON Schema tooling for editors

Both formats can be validated and autocompleted from a JSON Schema. The YAML tooling is one long-established server; the TOML tooling is split between an older project in maintenance mode and a newer, very active one.

### YAML: yaml-language-server

- [redhat-developer/yaml-language-server](https://github.com/redhat-developer/yaml-language-server), the server behind the Red Hat YAML extension for VS Code and usable from other LSP clients. Version 2.0.0 was published to npm on 2026-10-16; the repository had commits the day before this note.
- The README states: "Schema validation supports JSON Schema `draft-04`, `draft-07`, `2019-09`, and `2020-12`."
- A file is tied to a schema by a modeline comment (`# yaml-language-server: $schema=<url-or-path>`), the IntelliJ-style `# $schema: <url-or-path>` comment, a top-level `$schema` property, the `yaml.schemas` setting with file globs, or the SchemaStore catalog (on by default).
- JetBrains IDEs apply JSON Schemas to YAML natively: "Schemas from the JSON Schema Store can be applied to YAML files as well" ([IntelliJ IDEA help](https://www.jetbrains.com/help/idea/json.html)).

The modeline is a comment on line one, so a comment-preserving rewrite matters for it. Every YAML library tested kept the head comment.

### TOML: Taplo and Tombi

**Taplo** ([tamasfe/taplo](https://github.com/tamasfe/taplo)), the server behind the "Even Better TOML" VS Code extension.

- Latest release 0.10.0 on 2025-05-23; last commit 2026-07-28. The author stepped back in ["The future of the project"](https://github.com/tamasfe/taplo/issues/715) (2024-12: "I can't see myself returning here"); a second maintainer has kept it alive since.
- Schema support is documented as "All features from the Draft 4 specification" ([developing schemas](https://taplo.tamasfe.dev/configuration/developing-schemas.html)). Newer drafts are not mentioned.
- The README describes it as a "TOML v1.0.0 toolkit".
- Association, in priority order ([using schemas](https://taplo.tamasfe.dev/configuration/using-schemas.html)): editor or CLI setting, a `#:schema <path-or-url>` directive at the top of the file, a root `$schema` key, rules in `.taplo.toml`, a schema catalog.

**Tombi** ([tombi-toml/tombi](https://github.com/tombi-toml/tombi)), a formatter, linter and language server.

- Latest release v1.12.0 on 2026-12-09, with several releases a month. It has one principal developer, a point raised by Taplo's maintainer in the issue above.
- Its [JSON Schema page](https://tombi-toml.github.io/tombi/main/docs/json-schema/) lists support for draft-07, 2019-09 and 2020-12, with `$comment`, `readOnly` and `writeOnly` not implemented.
- Association, in priority order: a `#:schema` directive in the file's top comment, the Tombi configuration file, the JSON Schema Store.
- It defines `x-tombi-*` schema extensions, including `x-tombi-toml-version` (1.0.0 or 1.1.0) and `x-tombi-table-keys-order`. Its formatter can reorder keys from the schema, which would interact with any promise to keep hand-written order.

Taplo and Tombi share the `#:schema` directive syntax. Whether JetBrains IDEs apply JSON Schemas to TOML files was not established; the IntelliJ help page mentions YAML and not TOML.

### Either format

The schema itself is format-neutral. One JSON Schema for the pipeline file can be generated from, or checked against, the Go structs and published for both editors. Submitting it to [SchemaStore](https://www.schemastore.org/) would make it apply by filename pattern with no per-file directive in yaml-language-server, Taplo, Tombi and JetBrains (for YAML).

## Trade-offs to weigh

These are the points the later decision will turn on. None of them is decided here.

1. **Fidelity versus stability of the dependency.** The only library that left untouched lines untouched was go-toml's `unstable/edit`, and it is unreleased, explicitly outside the compatibility promise, five months without a commit, and has an open silent-corruption bug in one edge case. The most stable dependency, `go.yaml.in/yaml/v4`, keeps comments and order but reformats every file it writes.
2. **Reformatting can be made a one-time cost.** With go-yaml, the first UI save of a hand-edited file produces a noisy diff; later saves are stable, because the output is already in the library's form. A `scoot fmt` command or a check in CI that holds every file in canonical form would remove the surprise, at the price of not honouring hand-chosen blank lines and alignment. Blank lines between groups of keys cannot be kept at all on that path.
3. **goccy sits in between and has the weakest outlook.** It keeps blank lines and indentation, but it deleted a comment in one tested case, needs care to keep trailing comments on edited values, misbehaves on CRLF input, and has had no maintainer activity for eight months.
4. **Line endings.** Only go-toml `unstable/edit` preserved CRLF. Every other library would need the caller to detect and restore line endings, or the project would need a `.gitattributes` rule.
5. **Strict decoding is good on both sides.** go-yaml v3/v4 and go-toml report every unknown key with a line number. go-toml and goccy add a column and a source excerpt. goccy reports only one error at a time.
6. **A text-patch approach is possible for YAML but was not tested.** `yaml.Node` exposes `Line` and `Column`, so a UI edit could in principle be applied as a splice into the original bytes, with the library used only to locate the value and to validate the result. That is what go-toml's edit package does internally for TOML. It would be scoot's own code to write and test.
7. **Editor tooling favours YAML on maturity, not on capability.** Both formats get completion and validation from a JSON Schema. YAML has one dominant server with current-draft support and native JetBrains support. TOML users would be on Taplo (Draft 4, maintenance mode) or Tombi (current drafts, young, one developer).
8. **Format semantics, outside this ticket's scope.** go-yaml "retains selected YAML 1.1 behavior ... including legacy octal notation and `yes`/`no` booleans when loading into typed Go bools". TOML has no such implicit typing but is more verbose for lists of nested records (`[[columns]]`).

## Not verified

- go-yaml and goccy behaviour on multi-document files, tabs, or very large files.
- Whether normalising CRLF to LF before parsing fully cures goccy's CRLF output.
- JetBrains JSON Schema support for TOML.
- The three zero-star TOML editing libraries.
- Taplo's behaviour with schemas written for drafts newer than Draft 4.
