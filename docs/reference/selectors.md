# Selectors and tags

For the person who runs scoot: how `--select` and `--exclude` pick the pipelines of a run.

`--select` takes one or more selectors, each an exact pipeline name or `tag:<tag>`; several are a union. `--exclude` takes the same and is subtracted after. With no `--select` every pipeline is selected. There are no wildcards or graph operators. A selector that matches nothing, a project with no pipelines, and an exclusion that removes everything are errors (exit 2).

```sh
scoot run --select tag:nightly --exclude fact_activity
```

`plan` and `run` take the same flags, so a plan previews exactly the matching run. `status` takes them to filter. Selected pipelines run one at a time in ascending name order, but that order is not a contract: pipelines are independent, and a failed pipeline run never stops the others. For staged ordering, run twice with different selectors.
