# The engine's result types are the JSON contract

The engine is a Go interface with one operation per command (`Validate`, `Plan`, `Run`, `Status`, `Doctor`). Each takes a request value and returns a result value; `Run` also reports events to a sink. Requests, results, events and errors are plain data with JSON tags, and the document a command prints under `--format json` is exactly its result, marshalled. The JSON log line `run` writes is an event with a timestamp added. The CLI renders its text forms from the same values and adds no fact the JSON lacks.

The alternative was to keep the engine's types private to Go and have the CLI map them into its own document types. That lets the Go types be renamed freely, but it defines every document twice, lets the text and JSON forms drift apart, and leaves a later transport (steps 5 and 6) to invent a third shape. With one definition, the wire format a transport needs is the document that is already a contract.

## Consequences

- The field names and code values of the engine's exported types are a public contract. A field may be added; renaming or removing one, or changing a JSON tag, is a breaking change that needs a version bump.
- These types hold nothing a document cannot: no functions, channels, interfaces or Go error values. An error inside a result is a code and a message. The context and the event sink are the only things crossing the interface that are not data.
- Every field is always present, `null` when it does not apply, and lists are never `null`, so a consumer does not have to guess from a missing key.
- The engine redacts password values from everything that leaves it, so no caller, CLI or transport, ever holds one.
- The engine writes nothing to stdout, stderr or a logger. What the user sees is entirely the caller's rendering of results and events.

## Amendment: the version is the engine version, and the extension fields leave the contract

*Added 22 December 2026, decided with the owner (#191).*

The first consequence above says a removal "needs a version bump" and does not say of what. Oracle and SQL Server are moving from DuckDB extensions to Go drivers, and three names in the contract exist only for the extensions, so the question had to be answered.

- **The engine version is the contract's version.** No document carries a contract or schema version of its own. A project names its engine version exactly, so nobody takes a new engine without editing that key. Before 1.0 a breaking change is a minor version; from 1.0 it is a major one. Either way the release notes list it. The alternative was a second number in every document, which would be one more thing to keep in step with the first.
- **The promise starts at the first release.** No version of scoot has been released, and the owner knows of nothing outside the repo that reads the names below. A removal before the first release needs no bump.
- **Three names are removed, not kept empty,** in the change that removes the last extension (the SQL Server target cutover, when ADR 0007, the install, is retired): the `extensions` key of `--version`, the check code `extension_loads` and the error code `extension_unavailable`. The image's labels for extension versions go with them. If a release has been made before that change, the release that carries it is a minor version and its notes list the three.
- **Nothing replaces them.** `--version` does not report the drivers' versions: they are compiled in and fixed by the engine version. `doctor` gains no check: `source_connects` and `environment_connects` already test each connection, and with no extension to fail first, every source and the environment are always tried.
- **Until then the names stay and only what they hold changes.** When Oracle moves to its driver, `doctor` reports one `extension_loads` check where it reported two, so `checks` and `summary.checks` are one fewer, and `extensions` lists `mssql` alone. That is not a change to the contract.

The alternative for `extensions` was to keep the key as an empty list for ever. It would protect a reader that does not exist and would read as though a build could hold extensions. A later round that brings a DuckDB extension back can add a field then, which breaks nothing.

## Amendment: four lists of the plan document stay null

*Added 28 December 2026, decided with the owner (#394).*

The consequence above says that lists are never `null`. Four lists of the plan document have been `null` since the first release, where there is none:

- `pipelines[].clustered_index`, for a heap;
- `pipelines[].definition`, where the target is there already and the run would not be its first;
- `pipelines[].definition_changes[].from.clustered_index` and `pipelines[].definition_changes[].to.clustered_index`, on a side with no index and in a change of a column.

**They stay `null`, and they are the only exception.** To make them empty lists would change a released contract. `TestNoListOfADocumentACommandPrintsIsNull` (`internal/engine`) walks every document a command prints and names the four, so that a fifth fails it.

**Documents are printed in one place.** A command hands its result to `engine.Document` (`internal/engine/document.go`), which prints every list the engine left out as `[]`, but for a field tagged as one of the four. No command marshals a result itself, which `TestEveryCommandPrintsItsDocumentThroughTheEnginesPrinter` (`internal/cli`) holds. A caller that takes the Go types and marshals them itself has to do the same.

## Amendment: `scoot init` calls no operation

*Added 31 December 2026, decided with the owner (#518).*

`scoot init` is the exception to one engine operation per command: it writes the files of a project that is not there yet, so it has no project to read and nothing to connect to, and the command line does all of it. Its document is still a type of the engine (`InitResult`), printed by `engine.Document` and under the contract above.
