# Scoot's documentation

For anyone who writes a scoot project or runs one: the pages there are, by what you are trying to do. Words in **bold** on a page are defined in the [glossary](../GLOSSARY.md).

- An author is the person who writes a project's files.
- An operator is the person who runs scoot on a server.

## Tutorial

- [Load your first CSV file](tutorials/load-your-first-csv-file.md), for a newcomer with Docker: from an empty folder to 500 sales orders in a table, and a second run that loads nothing.

## Reference

- [The project file](reference/project-file.md): every key of `scoot_project.yaml` and of its environments, and how long runs are kept.

## The guides

These are being moved to pages of their own, a section at a time. What has not moved yet is here.

- [Authoring pipelines](authoring.md), for an author: source files, pipeline files, strategies, types and data files.
- [Operating scoot](operations.md), for an operator: installing, connecting, recovering from a failed run, upgrading.
- [Calling scoot from Airflow](airflow.md), for whoever writes the DAG.
