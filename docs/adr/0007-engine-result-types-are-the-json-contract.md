# The engine's result types are the JSON contract

The engine is a Go interface with one operation per command (`Validate`, `Plan`, `Run`, `Status`, `Doctor`). Each takes a request value and returns a result value; `Run` also reports events to a sink. Requests, results, events and errors are plain data with JSON tags, and the document a command prints under `--format json` is exactly its result, marshalled. The JSON log line `run` writes is an event with a timestamp added. The CLI renders its text forms from the same values and adds no fact the JSON lacks.

The alternative was to keep the engine's types private to Go and have the CLI map them into its own document types. That lets the Go types be renamed freely, but it defines every document twice, lets the text and JSON forms drift apart, and leaves a later transport (steps 5 and 6) to invent a third shape. With one definition, the wire format a transport needs is the document that is already a contract.

## Consequences

- The field names and code values of the engine's exported types are a public contract. A field may be added; renaming or removing one, or changing a JSON tag, is a breaking change that needs a version bump.
- These types hold nothing a document cannot: no functions, channels, interfaces or Go error values. An error inside a result is a code and a message. The context and the event sink are the only things crossing the interface that are not data.
- Every field is always present, `null` when it does not apply, and lists are never `null`, so a consumer does not have to guess from a missing key.
- The engine redacts password values from everything that leaves it, so no caller, CLI or transport, ever holds one.
- The engine writes nothing to stdout, stderr or a logger. What the user sees is entirely the caller's rendering of results and events.
