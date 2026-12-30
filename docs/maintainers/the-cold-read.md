# The cold read

For the maintainer who is about to release: how to have a reader who has never seen the repository follow the docs, and what to do with what the reader had to guess. [The release procedure](releasing.md#the-pages-run-again-by-hand) names the seven pages and says when.

A cold read finds what no test can: the step a page left out because its writer knew it. The first one, in December 2026, found that no how-to page said how a reader comes by scoot or a project.

## Who does what

You are not the reader. You prepare what the reader is given, start the reader, read what it did, correct the pages, and start a new reader on each corrected page.

**The reader is an agent that has never seen the repository:** a fresh one for each page, with no memory of the last. A reader that has read a page once knows what it left out, and is no longer cold.

## What the reader is given

A folder outside any checkout, one for each reader, that holds a copy of these and nothing else of the repository:

- `README.md` and `GLOSSARY.md`;
- `docs/README.md`;
- `docs/tutorials`, `docs/how-to`, `docs/reference` and `docs/explanation`.

Beside them, a note of one page that says what the reader has, as a person at their own desk would know it:

- **The release.** The image, under the tag the pages name. Before the release is published, build it from the commit (`scripts/build-image.sh ghcr.io/druarnfield/scoot:X.Y.Z X.Y.Z`), say in the note that it is on the machine and not in the registry, and remove the tag afterwards. A reader who pulls all the same is refused with `manifest unknown`, because the tag is not in the registry, and goes on with the image that is there: the pull stays untested until the release is out.
- **Files.** The tutorial's reader is handed none: the page says how to get its file. The readers of the pages for a folder of CSV files, a workbook and a broken or changed data file are handed the folder that `scripts/adventure-works-dataset.sh FOLDER files` makes, and told in one sentence that it stands in for their own files.
- **A SQL Server.** The how-to pages open with what the reader needs and set none of it up. Start a SQL Server container for each reader, make the empty database, and give its address, login and password in the note, with a line that runs SQL on it. Say that its certificate is self-signed: the reader would know that of their own server.
- **A stopped pipeline,** for the page on a broken or changed data file. Make the project of the CSV page, load a few days of files, and add a day's file with a record cut short. For the page's last section, make a second project whose target was first loaded from a table and then pointed at the files.

## What the reader is told

Say this, and no more. Do not say what the page is meant to teach, or what you expect it to find.

- You are a data engineer who was sent these docs. Follow the named page from the docs alone, and run every command it gives.
- You may read any page of the folder. You may not read any other path of this machine's repositories, ask anyone, search the web for scoot, or run scoot's own help to learn what a page did not say.
- At each point where the page did not tell you what to do, or what you saw differed from the page, write down what it guessed and why, or what differed, and go on.
- Finish with three lists: what it guessed, what differed, and whether it reached the page's end.

## The pages that need a server

Three pages are read with the dev servers standing in for the reader's own (`docs/agents/dev-servers.md`): starting them needs the owner's yes, and they are deallocated when the last reader is done.

- **The reader never sees a server's value:** no address, login or password of a dev server may be in the reader's note, in what it is told, in what a command prints for it, or in a file it writes. An agent's transcript is a log that is kept.
- **Give the reader the wrapper:** a copy of `scripts/dev-servers-docker-run.sh` in its folder, which takes the arguments of `docker run`. It sets the variables the pages name (`WAREHOUSE_*`, `AW_SQLSERVER_*` and `AW_ORACLE_*`) in the container from `~/dev-servers/connection.env`. In what is printed an address reads as the server's name, a password as `(hidden)` and a login as `(login)`.
- **Tell the reader** to run `docker run` through it and not to print its environment. Say too that a login is hidden wherever it stands as a word, so that an ordinary sentence may read "the (login) CAs".
- **Prove the wrapper first.** `make test-cold-read` holds it with made-up values. On the real file, run it with a command that prints its whole environment, and search what comes out for every value of the file.
- **What part two does not prove:** the wrapper sets every host, login and password, so no reader of part two chooses one or writes an env file. Part one's readers do: each is given its own server's address in its note, and writes it in.
- **Oracle over TCPS** is read against the dev machine's container Oracle, whose listener has a TCPS address and whose CA and wallet are in `internal/testdb/testdata/oracle-tcps/`. The dev server `oracle` has none.
- **Airflow** is the dev machine's (`docs/agents/airflow.md`), started with a DAGs folder of the reader's own in place of `infra/airflow/dags`, which holds the page's DAG file already. The override `infra/airflow/compose.dags.yaml` mounts the folder that `SCOOT_AIRFLOW_DAGS` names, by its full path:

  ```
  COMPOSE_FILE=compose.yaml:compose.dags.yaml SCOOT_AIRFLOW_DAGS=/the/readers/dags infra/airflow/up.sh
  ```

  When the reader is done, `infra/airflow/up.sh` by itself puts the repository's folder back, and `infra/airflow/down.sh` stops Airflow either way.
- Make a database on `target` for each reader, and drop it when the reader is done.
- **Tell the Airflow reader to clear, trigger and mark only its own runs.** The Airflow holds the runs of earlier work under the same DAG names. In December 2026 a reader cleared the failed tasks of a DAG with no run named, and a failed task of an older run ran again and now reads `success`.

## What to do with what comes back

- **A guess is a fault of the page.** Correct the page so that the next reader does not have to make it. Begin with a docs test where one can hold the correction.
- **A difference is a claim that may be wrong.** Run it yourself before you change the page.
- **A fault of scoot is not papered over on the page.** File it as an issue.
- **A corrected page is read again, by a new reader,** until a read reaches the end with nothing to correct.
- **Record it in the pull request:** for each page what the reader had to guess, what differed, what was changed, and how the second read went.
- **Before you delete anything, search the readers' folders for each value** of `~/dev-servers/connection.env`. Keep the name of any file that matches until the match is explained, and tell the owner of it: in December 2026 two files matched and were deleted before anyone had looked.

Then leave nothing behind: the containers, the image's tag, the readers' folders and the databases on `target`.
