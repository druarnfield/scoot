# Find out why a pipeline began to fail

For the operator whose pipeline has begun to fail: where `scoot status --history` says to look first. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

**`scoot status --history <pipeline>`** shows one pipeline's pipeline runs, newest first: use it to see when it began to fail or to slow down, and whether its declaration changed just before (see [One pipeline's history](../reference/run-record.md#one-pipelines-history)).

**Where it began to fail.** When the pipeline has failed since it last succeeded, the lines above the list name its last success and the first failure after it, even where `--limit` leaves them out of the list, and say whether the declaration changed between the two. That is where to look first:

| It says | Look first at |
|---|---|
| The declaration changed | The pull request that changed the pipeline's files. An edited comment counts as a change |
| The declaration did not change | The source and its data, then the error itself |
| It is not known: the fingerprint of the declaration was not recorded | Either. An older engine, v0.1.0, made one of the two or both. Nothing is said to be unchanged |
| No success of this pipeline is recorded | The error. There is nothing to compare with |

Only a pipeline run that `failed` counts as a failure here: an `interrupted` one is in the list and is not where the pipeline is said to have begun to fail.

[One pipeline's history](../reference/run-record.md#one-pipelines-history) has everything the view shows.
