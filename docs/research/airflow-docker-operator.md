# What Airflow's Docker operator gives a container

Research for issue #9. Researched 2026-12-17.

**Question.** When Airflow 3.x (an early 3.x release, exact version unknown) runs the scoot image through the Docker socket with `DockerOperator`, what does the container receive and what does Airflow read back?

**Scope.** Airflow 3.0.0 to 3.4.1 and `apache-airflow-providers-docker` 4.3.1 to 4.6.1 (the versions the Airflow 3 constraints files pin). `DockerSwarmOperator` and the `@task.docker` decorator are out of scope.

**How claims are labelled.**

- **[source]** read from the source code at the linked tag.
- **[docs]** stated in official documentation.
- **[tested]** observed by running the operator against a local Docker Engine 29.10.2 with two installs: Airflow 3.0.6 + provider 4.4.2 + docker-py 7.1.0 ("old"), and Airflow 3.4.1 + provider 4.6.1 + docker-py 7.2.0 ("new"). The scripts are in [`airflow-docker-operator-probe/`](airflow-docker-operator-probe/). They call `DockerOperator.execute()` and `on_kill()` directly, reproducing the task runner's timeout and SIGTERM wrappers by hand. No scheduler, API server or supervisor was running.
- **[inferred]** follows from the above but was not observed directly.

---

## 1. Summary for the two decisions

### Secrets

1. Every environment variable route (`environment`, `private_environment`, `env_file`) ends in the same place: the container's `Config.Env`. Anyone who can reach the Docker socket can read it with `docker inspect`. The three differ only in what Airflow itself shows.
2. `environment` and `env_file` are template fields, so their rendered values are stored in the metadata database and shown in the Rendered Templates view. `env_file` is not a path handed to Docker: Airflow reads the file on the worker, renders it with Jinja, and stores the rendered *contents*.
3. Redaction of rendered fields is by key name (`password`, `secret`, `token`, ...) in every 3.x version. Redaction by *value* (a connection password placed under an innocuous key such as `SCOOT_TARGET_DSN`) only works from Airflow 3.1.4. Before that the value is stored in clear.
4. `private_environment` is not templated and never reaches the Rendered Templates view, but because it is not templated it cannot use `{{ conn.x.password }}`. Its value must be computed in the DAG file at parse time.
5. A bind-mounted secrets file (`mounts`) shows only its path in Airflow and nothing in `docker inspect` beyond the path. With a local socket the source path is a path on the Docker host.
6. Airflow passes nothing to the container by default: no `AIRFLOW_CTX_*` variables, no run id, no try number. Only `AIRFLOW_TMP_DIR` when the temp mount is on.

### Logging and exit codes

1. There are exactly three outcomes available: exit 0 is success, an exit code listed in `skip_on_exit_code` is skipped, anything else is failed (and retried if retries remain). The operator has no "fail without retry" code.
2. stdout and stderr are merged into one stream with no marker for which was which, and their relative order is not preserved.
3. Line integrity depends on the provider version. Before provider 4.5.1 the operator logs one record per stream *chunk*, so any line over about 16 KB, and a small share of lines in any fast burst, is split into separate log records. Airflow 3.0.0 to 3.1.3 pin providers older than 4.5.1. From 4.5.1 lines are reassembled and single-stream JSON lines of 200 KB survive intact.
4. Even on the newest provider, writing to both stdout and stderr at once can splice one stream's line into the middle of the other's. Scoot should write all log output to one stream.
5. `do_xcom_push` defaults to true, so unless the DAG turns it off, the last output line of every run is stored in the metadata database as the task's XCom.
6. Scoot must handle SIGTERM and exit within a few seconds. On kill or timeout the container gets SIGTERM, then SIGKILL 10 seconds later, but the Airflow task process is itself killed 5 seconds after its own SIGTERM on Airflow 3.0 to 3.3. On Airflow 3.0.0 to 3.0.3 a UI kill does not stop the container at all.
7. `auto_remove="success"` combined with `execution_timeout` leaves the container running after the task is marked failed. This reproduces on the newest versions.

---

## 2. Version map

Provider versions pinned by each Airflow release's constraints file (`constraints-<version>/constraints-3.12.txt` in `apache/airflow`), with the behaviour changes that matter here. All 4.x providers depend on `docker>=7.1.0` and `python-dotenv>=0.21.0`.

| Airflow | Pinned docker provider | Notes |
|---|---|---|
| 3.0.0, 3.0.1 | 4.3.1 | `on_kill` never called by the task runner |
| 3.0.2 | 4.4.0 | `on_kill` called on `execution_timeout` |
| 3.0.3 | 4.4.1 | `mounts` becomes a template field |
| 3.0.4 to 3.0.6 | 4.4.2 | `on_kill` called on SIGTERM (UI kill, heartbeat failure) |
| 3.1.0 to 3.1.3 | 4.4.3, 4.4.4 | |
| 3.1.4 | 4.5.0 | Worker-side value redaction of rendered fields |
| 3.1.8 | 4.5.2 | Includes provider 4.5.1 line reassembly fix |
| 3.2.0 | 4.5.3 | Undecodable bytes become U+FFFD instead of lone surrogates |
| 3.3.0 | 4.5.7 | `on_kill` removes the container when `auto_remove="force"` |
| 3.4.0, 3.4.1 | 4.6.1 | Supervisor kill grace becomes `[core] killed_task_cleanup_time` (60 s); `docker_conn_id` templated |

The provider is installable independently of Airflow. Provider 4.5.0 and later require Airflow 2.11 or later, so the line-handling fix (4.5.1) can be installed on any Airflow 3.0.x. Whether production has done so is unknown.

Provider changes, from the [changelog](https://github.com/apache/airflow/blob/providers-docker/4.6.1/providers/docker/docs/changelog.rst) and by diffing `operators/docker.py` between tags:

| Provider | Change |
|---|---|
| 4.0.0 | Removed `skip_exit_code` (use `skip_on_exit_code`), `use_dill`, `get_hook()` |
| 4.4.1 | `mounts` added to `template_fields` (#52451) |
| 4.4.3 | Logging switched to structlog (#52651) |
| 4.5.0 | Minimum Airflow 2.11 |
| 4.5.1 | "Handle mid line chunking when writing docker stream to logs" (#59071) |
| 4.5.3 | Decode errors: `surrogateescape` replaced by `replace` (#62632) |
| 4.5.6 | `mounts` accepts dicts (#66553) |
| 4.5.7 | `on_kill` respects `auto_remove="force"` (#67225) |
| 4.6.0 | `docker_conn_id` added to `template_fields` (#73286) |

---

## 3. Environment variables and secrets

### 3.1 What the operator sends

The container environment is built in one expression [source]:

```python
environment={**env_file_vars, **self.environment, **self._private_environment},
```

([`operators/docker.py` L399-405, provider 4.6.1](https://github.com/apache/airflow/blob/providers-docker/4.6.1/providers/docker/src/airflow/providers/docker/operators/docker.py#L399-L405); identical in 4.3.1.)

So precedence is `private_environment` over `environment` over `env_file`. [tested] on both installs: with `A` in `env_file` and `environment`, and `B` in `environment` and `private_environment`, the container saw `A=from_environment`, `B=from_private`.

Nothing else is added. The operator does not forward `AIRFLOW_CTX_DAG_ID` and friends, the run id, the logical date or the try number [source: the `create_container` call is the only place the environment is set]. The one exception is `AIRFLOW_TMP_DIR`, set when the temp directory mount succeeds (section 8). If scoot wants the run id or try number it must be passed explicitly, for example `environment={"SCOOT_RUN_ID": "{{ run_id }}", "SCOOT_TRY": "{{ ti.try_number }}"}`.

### 3.2 The parameters

| Parameter | Templated | In Rendered Templates view | Notes |
|---|---|---|---|
| `environment` (dict) | yes | yes | Values may use `{{ conn.x.password }}`, `{{ var.value.y }}` |
| `private_environment` (dict) | no | no | Docstring: "These are not templated, and hidden from the website." Stored as `self._private_environment` |
| `env_file` (str) | yes, and `.env` is a template extension | yes, the rendered file contents | See 3.3 |
| `command` | yes | yes | Secrets in CLI arguments are visible |
| `mounts` | yes from 4.4.1 | yes (paths only) | |
| `image`, `container_name` | yes | yes | |
| `docker_conn_id` | yes from 4.6.0 | yes (the id only) | Registry login only, see 3.6 |

`template_fields` and `template_ext` are at [L212-226](https://github.com/apache/airflow/blob/providers-docker/4.6.1/providers/docker/src/airflow/providers/docker/operators/docker.py#L212-L226) [source].

### 3.3 `env_file` is not what it looks like

The docstring calls it "Relative path to the `.env` file", but [source]:

- `template_ext` includes `.env`. Airflow's templating treats a templated string field ending in a template extension as a file to load from the DAG folder or `template_searchpath`, and replaces the attribute with the file's Jinja-rendered contents.
- At run time the operator parses `self.env_file` as dotenv *content*, not as a path: `dotenv_values(stream=StringIO(env_str))` ([L552-561](https://github.com/apache/airflow/blob/providers-docker/4.6.1/providers/docker/src/airflow/providers/docker/operators/docker.py#L552-L561)).

Consequences:

- The file is read by the Airflow worker from the DAG bundle, not by Docker from the host. It is not equivalent to `docker run --env-file`.
- The rendered contents are a template field, so the whole file is sent to the API server and stored for the Rendered Templates view (`template_fields_renderers = {"env_file": "yaml"}`). Only values the secrets masker already knows are redacted.
- A string that does not end in `.env` is treated as the content itself. [tested]: `env_file="A=1\nD=2\n"` set `A` and `D` in the container.

`env_file` is therefore the leakiest of the three for secrets.

### 3.4 What leaks where

**Docker side.** All three routes land in the container config. [tested]: `docker inspect --format '{{json .Config.Env}}'` listed the `private_environment` values alongside the others. Anyone with access to the Docker socket can read them for as long as the container exists (indefinitely with `auto_remove="never"`).

**Operator's own log lines.** The operator logs the image name, pull progress, and "Stopping docker container". It does not log the environment or the command [source]. On failure the exception message is `Docker container failed: {'StatusCode': N}` [tested]; the captured output lines are attached to the exception object as `.logs` but are not in the message.

**Container output.** Everything the container writes to stdout or stderr goes into the task log (section 5). If scoot prints a credential, it is in the log, subject only to the masker below.

**Rendered Templates view.** The task runner serialises every template field after rendering and sends it to the API server, which stores it [source: `_serialize_rendered_fields` and `SetRenderedFields` in `task_runner.py`]. Values longer than `[core] max_templated_field_length` (default 4096) are truncated. Redaction:

- *By key name, all 3.x versions.* The API server redacts on write (`RenderedTaskInstanceFields._redact`, [3.0.0](https://github.com/apache/airflow/blob/3.0.0/airflow-core/src/airflow/models/renderedtifields.py#L147-L154)). The masker recurses into dicts and replaces the value of any key whose lower-cased name contains a sensitive keyword [source: `should_hide_value_for_key`]. Default keywords [docs]: `access_token, api_key, apikey, authorization, passphrase, passwd, password, private_key, secret, token, keyfile_dict, service_account`, extendable with `[core] sensitive_var_conn_names`. So `environment={"SCOOT_MSSQL_PASSWORD": ...}` is shown as `***`.
- *By value, Airflow 3.1.4 onward.* From 3.1.4 the task process itself redacts rendered fields before sending them, using the secrets registered in that process when a Connection or Variable was fetched ([3.1.4 `task_runner.py`](https://github.com/apache/airflow/blob/3.1.4/task-sdk/src/airflow/sdk/execution_time/task_runner.py#L766-L782); the comment there reads "This ensures that the secrets those are registered via mask_secret() on workers / dag processor are properly masked on the UI"). In 3.0.0 to 3.1.3 the worker sends the rendered value unredacted unless it is over the truncation length ([3.0.0 `helpers.py`](https://github.com/apache/airflow/blob/3.0.0/airflow-core/src/airflow/serialization/helpers.py)), and the API server process has not seen the worker's secrets. [inferred]: on those versions a connection password rendered under a key name with no sensitive keyword, or embedded in `command` or `env_file` content, is stored and displayed in clear.

**Task log masking.** [docs] "Airflow will by default mask Connection passwords, sensitive Variables, and keys from a Connection's extra (JSON) field whose names contain one or more of the sensitive keywords when they appear in Task logs", by "looking for the specific value appearing anywhere in your output", and "the automatic masking is triggered by Connection or Variable access" ([Masking sensitive data](https://airflow.apache.org/docs/apache-airflow/stable/security/secrets/mask-sensitive-values.html)). In Airflow 3 the supervisor registers the password and extra of every connection, and the value of every variable, that it serves to the task process ([3.0.0 `supervisor.py` L1006-1018](https://github.com/apache/airflow/blob/3.0.0/task-sdk/src/airflow/sdk/execution_time/supervisor.py#L1006-L1018)) [source]. So a password that reached the container through `{{ conn.x.password }}` and is then printed by the container is replaced with `***` in the task log. A secret that never passed through Airflow (a mounted file, a value baked into the host) is not masked. Values shorter than `[logging] min_length_masked_secret` (default 5) are not masked.

### 3.5 Connections, Variables and secrets backends

- `DockerOperator` has no parameter that maps an Airflow Connection into the container. The only bridge is Jinja in a template field: `{{ conn.my_conn_id.login }}`, `{{ conn.my_conn_id.password }}`, `{{ conn.my_conn_id.extra_dejson.key }}`, `{{ var.value.name }}`, `{{ var.json.name.key }}` [docs: [Templates reference](https://airflow.apache.org/docs/apache-airflow/stable/templates-ref.html)].
- Templates are rendered in the task process on the worker, immediately before `execute`. Connection and Variable lookups go through the normal search path: a configured secrets backend first, then environment variables (`AIRFLOW_CONN_*`, `AIRFLOW_VAR_*`), then the metastore; a `[workers] secrets_backend` takes priority on workers [docs: [Secrets Backend](https://airflow.apache.org/docs/apache-airflow/stable/security/secrets/secrets-backend/index.html)]. A secrets backend therefore changes where the value comes from, not how it reaches the container or what leaks.
- `private_environment` cannot use any of this because it is not rendered. Its dict is built when the DAG file is parsed. The task process loads the DAG file itself before running the task, so reading `os.environ` there yields the worker's environment [inferred from the Airflow 3 execution model; not tested end to end]. A subclass that fills `_private_environment` inside `execute` from a hook is the other option.

### 3.6 The Docker connection

`docker_conn_id` is used only to log in to a container registry before pulling (`DockerHook.__login`: registry URL, username, password, optional `email` and `reauth` extras) [source: [`hooks/docker.py`](https://github.com/apache/airflow/blob/providers-docker/4.6.1/providers/docker/src/airflow/providers/docker/hooks/docker.py#L171-L199)]. It does not configure the daemon URL and passes nothing to the container. If it is `None` no login happens.

### 3.7 Mounted files

`mounts` takes `docker.types.Mount` objects (dicts too from provider 4.5.6). A bind mount of a host file or directory puts a secrets file in the container without it appearing in `Config.Env`, the rendered fields (beyond the path), or the task log. With a local socket the `source` is resolved by the Docker daemon on the host, not inside whatever container Airflow runs in. The operator has no support for Docker secrets (a Swarm feature) and no `--init` option.

---

## 4. Exit codes and task state

### 4.1 Mapping

After the log stream ends the operator calls `wait` and branches on `StatusCode` ([L439-445](https://github.com/apache/airflow/blob/providers-docker/4.6.1/providers/docker/src/airflow/providers/docker/operators/docker.py#L439-L445)) [source], [tested] on both installs:

| Container exit code | Operator raises | Task state |
|---|---|---|
| In `skip_on_exit_code` | `DockerContainerFailedSkipException` (an `AirflowSkipException`) | `skipped`, never retried |
| 0 (and not in the skip list) | nothing | `success` |
| Anything else | `DockerContainerFailedException` (an `AirflowException`) | `up_for_retry` if retries remain, else `failed` |

Details:

- `skip_on_exit_code` accepts an int or a container of ints; default `None` means no code skips. The skip check runs first, so `skip_on_exit_code=0` turns a clean exit into a skip [tested].
- Skipped is terminal: the task runner maps `AirflowSkipException` straight to `SKIPPED` without consulting retries ([3.0.0 `task_runner.py` L839-846](https://github.com/apache/airflow/blob/3.0.0/task-sdk/src/airflow/sdk/execution_time/task_runner.py#L839-L846)) [source]. Downstream tasks follow their trigger rules (default `all_success` skips them too).
- Failure is always retry-eligible. The task runner retries `AirflowException` when the server says retries remain; only `AirflowFailException` fails without retry ([same file, L851-869](https://github.com/apache/airflow/blob/3.0.0/task-sdk/src/airflow/sdk/execution_time/task_runner.py#L851-L869)), and the operator never raises it. There is no way to make a particular exit code mean "failed, do not retry" without subclassing the operator.
- The exit code is not exposed to callbacks or later attempts except inside the exception text (`Docker container failed: {'StatusCode': 3}`). A retry is a brand new container; it receives nothing from the previous attempt.
- A process killed by a signal reports 128 + signal number. A container the daemon had to SIGKILL after the stop grace period reports 137 [tested]. An OOM kill is also a SIGKILL, so it reports 137 as well [inferred].

### 4.2 Retries and container names

Each attempt calls `create_container` afresh. If `container_name` is fixed and the previous attempt's container still exists (default `auto_remove="never"`, or the orphan case in section 6), the next attempt fails at create with `409 Conflict ... container name ... is already in use` [tested]. Either leave `container_name` unset, template it with the try number, or use `auto_remove="force"`.

### 4.3 `auto_remove`

Values are `"never"` (default), `"success"`, `"force"`; booleans are rejected. The Docker-level `auto_remove` is always off (`create_host_config(auto_remove=False, ...)`); removal is done by the operator in a `finally` block after the run ([L460-464](https://github.com/apache/airflow/blob/providers-docker/4.6.1/providers/docker/src/airflow/providers/docker/operators/docker.py#L460-L464)) [source]:

- `"success"`: `remove_container(id)` with no force. Despite the name this runs in `finally` on every exit path, so failed containers are also removed once they have exited. It errors if the container is still running (section 6.3).
- `"force"`: `remove_container(id, force=True)`, which kills a running container.
- `"never"`: stopped containers accumulate on the host until something prunes them. [tested]: after a failed run the container remained in `Exited (3)`.

---

## 5. stdout, stderr and log lines

### 5.1 Capture

The operator attaches before starting the container: `cli.attach(container, stdout=True, stderr=True, stream=True)`, then iterates the stream until it closes ([L433-437](https://github.com/apache/airflow/blob/providers-docker/4.6.1/providers/docker/src/airflow/providers/docker/operators/docker.py#L433-L437)) [source].

- **Streams are merged.** docker-py is called without `demux`, so it discards the stream id of each frame and yields only the payload ([docker-py 7.1.0 `_read_from_socket`](https://github.com/docker/docker-py/blob/7.1.0/docker/api/client.py#L424-L441)). Nothing in the task log says whether a line came from stdout or stderr.
- **Cross-stream order is not preserved.** [tested, old install]: a line written to stderr third in program order arrived last.
- **Every line is logged at INFO** via `log.info("%s", line)`. The container's own level is not interpreted.
- **Streaming is live.** Lines appear in the task log as they arrive, not at the end.
- **Silence is safe.** The `timeout` parameter (default 60 s) is the Docker API call timeout, not a limit on quiet periods. [tested]: a container silent for 75 s completed normally with `timeout=60` and with `timeout=20`.
- **All lines are also held in memory** in a Python list for the life of the task, and attached to the failure exception [source: `fetch_logs` returns `log_lines`]. Very chatty runs cost worker memory.
- `tty` defaults to false. The docstring's remark that `tty` "needs to be set [to] see logs" is wrong for current versions; logs were captured with `tty=False` in every test.

### 5.2 Line handling by provider version

**Provider 4.3.1 to 4.5.0** ([4.5.0 source](https://github.com/apache/airflow/blob/providers-docker/4.5.0/providers/docker/src/airflow/providers/docker/operators/docker.py#L60-L67)):

```python
for log_chunk_raw in log_stream:
    log_chunk = stringify(log_chunk_raw).rstrip()
    log_lines.append(log_chunk)
    for log_chunk_line in log_chunk.split("\n"):
        log.info("%s", log_chunk_line)
```

Each stream chunk is treated as if it ended on a line boundary. It does not: docker-py yields whatever each socket read returns, which can be part of a frame ([`frames_iter_no_tty`](https://github.com/docker/docker-py/blob/7.1.0/docker/utils/socket.py#L106-L124)), and the daemon's frames follow pipe reads, not lines.

**Provider 4.5.1 onward** ([4.6.1 source, L60-79](https://github.com/apache/airflow/blob/providers-docker/4.6.1/providers/docker/src/airflow/providers/docker/operators/docker.py#L60-L79)) buffers across chunks, splits on `\n` only, and flushes the remainder at end of stream.

[tested] results, JSON lines written to a single stream unless stated:

| Case | Old (provider 4.4.2) | New (provider 4.6.1) |
|---|---|---|
| 100 small lines, one every 20 ms | 100 of 100 intact | 100 of 100 intact |
| 20,000 lines of about 110 bytes, written as fast as possible | 86 broken (20,043 records) | all intact |
| 3 lines of 4,000 bytes | intact | intact |
| 3 lines of 16,000 bytes | 2 of 3 broken | intact |
| 3 lines of 40,000 bytes | all broken, split at 32,768 chars | intact |
| 3 lines of 200,000 bytes | all broken, 21 records | intact |
| 20,000 lines on stdout and 20,000 on stderr concurrently | 142 broken | 8 broken |
| 100 alternating stdout/stderr lines, 20 ms apart | intact | intact |
| One 200 KB stdout line followed at once by a stderr line | split at 32,768 | stderr line spliced into the stdout line at byte 131,072; both corrupted |

Reading of these results:

- On a provider older than 4.5.1 a JSON log line is not guaranteed to arrive as one record. Short lines written at a human pace survive; bursts and anything approaching 16 KB do not. A "broken" line is two or more consecutive records that are each invalid JSON.
- From 4.5.1 a line of any tested size survives provided only one stream is in use.
- The two-stream corruption on the new provider is a consequence of merging: the daemon copies stdout and stderr independently, so a frame from one can land between two frames of a long line on the other, and the operator cannot tell them apart [inferred from the 131,072 + 35 character record observed]. It cannot be fixed from the DAG side. Writing all log output to one stream avoids it.
- The burst test used `awk`, which block-buffers its output, so writes did not end on line boundaries. A writer that issues one `write` per line (Go's `os.Stderr` is unbuffered) gives the daemon better-aligned data, which may lower the rate on old providers; that was not measured.

### 5.3 Other per-line transformations

[tested] unless noted:

| Input | Old (4.4.2) | New (4.6.1) |
|---|---|---|
| Trailing whitespace | stripped at the end of each *chunk* only, kept on inner lines | stripped from every line (`rstrip()`), including a trailing `\r` |
| Leading whitespace | kept | kept |
| Empty line | logged as an empty record | logged as an empty record |
| Final line with no newline | logged | logged |
| Invalid UTF-8 byte | lone surrogate (`\udcff`) in the record, up to provider 4.5.2 | U+FFFD replacement character, from 4.5.3 |

A line beginning `::group::` or `::endgroup::` is likely to be treated as a collapsible group marker by the Airflow UI; the operator itself emits these around image pulls [source]. Scoot should not start lines with `::`.

### 5.4 What happens to the line inside Airflow

The line becomes the message of an Airflow log record. In Airflow 3 task logs are written as JSON lines by structlog ([3.0.0 `sdk/log.py`](https://github.com/apache/airflow/blob/3.0.0/task-sdk/src/airflow/sdk/log.py)), so a JSON line from scoot is stored as an escaped string in the `event` field of Airflow's own JSON record, with Airflow's timestamp, level `info` and logger name added [source]. It is not parsed or flattened. The secrets masker runs over it, which can replace substrings with `***` (this does not break JSON validity). How the UI renders such a line, and whether a remote log handler alters it, was not tested.

---

## 6. Timeout and kill

There are two layers with independent clocks: Airflow stopping its own task process, and the Docker daemon stopping the container.

### 6.1 What the operator does when asked to stop

`on_kill` ([L535-550](https://github.com/apache/airflow/blob/providers-docker/4.6.1/providers/docker/src/airflow/providers/docker/operators/docker.py#L535-L550)) [source]:

1. If no container was created, return.
2. `cli.stop(container_id)` with no timeout argument.
3. Provider 4.5.7 onward only: if `auto_remove == "force"`, force-remove the container, ignoring errors.

`docker stop` semantics [docs: [docker container stop](https://docs.docker.com/reference/cli/docker/container/stop/)]: "The main process inside the container will receive SIGTERM, and after a grace period, SIGKILL." The signal can be changed with `STOPSIGNAL` in the image; the grace period defaults to 10 seconds for Linux containers and can be changed per container with `--stop-timeout`. The operator exposes neither `stop_signal` nor `stop_timeout`, so the image's `STOPSIGNAL` and the daemon's 10 seconds apply. docker-py blocks for up to its API timeout plus 10 seconds waiting for the stop ([`stop`](https://github.com/docker/docker-py/blob/7.1.0/docker/api/container.py#L1202-L1212)). The daemon completes a stop even if the client goes away ("Cancelling the request should not cancel the stop", [moby `daemon/stop.go`](https://github.com/moby/moby/blob/master/daemon/stop.go)).

[tested]: a container that traps TERM and exits 7 stopped in under a second and reported `StatusCode: 7`; one that ignores TERM was killed after 10 seconds and reported 137.

Scoot runs as PID 1 in its container unless the image uses an init. Linux does not apply default signal actions to PID 1, so a PID 1 with no SIGTERM handler ignores the signal and is killed at 10 seconds. The operator cannot pass `--init`. Scoot needs an explicit SIGTERM handler, or the image needs an init such as `tini` as entrypoint.

### 6.2 When Airflow calls `on_kill`

| Airflow | `execution_timeout` expires | Task killed from UI/API, or heartbeat rejected |
|---|---|---|
| 3.0.0, 3.0.1 | `on_kill` not called (the code has `# TODO: handle on kill callback here`, [L1084-1086](https://github.com/apache/airflow/blob/3.0.0/task-sdk/src/airflow/sdk/execution_time/task_runner.py#L1072-L1086)) | not called; no SIGTERM handler is installed |
| 3.0.2, 3.0.3 | `on_kill` called | not called |
| 3.0.4 onward | `on_kill` called ([3.0.6 L1199-1212](https://github.com/apache/airflow/blob/3.0.6/task-sdk/src/airflow/sdk/execution_time/task_runner.py#L1199-L1212)) | called from a SIGTERM handler ([3.0.6 L885-893](https://github.com/apache/airflow/blob/3.0.6/task-sdk/src/airflow/sdk/execution_time/task_runner.py#L885-L893)) |

[source], found by reading `task_runner.py` at each 3.0.x tag. Where `on_kill` is not called the task process dies and the container keeps running with nothing attached to it [inferred]. On 3.0.0 and 3.0.1 the `finally` block still runs on timeout, so `auto_remove="force"` does remove the container there.

For comparison, Airflow 2.11 called `on_kill` in both cases ([`taskinstance.py`](https://github.com/apache/airflow/blob/2.11.0/airflow/models/taskinstance.py#L3107-L3119)).

### 6.3 `execution_timeout`

The timeout is a `SIGALRM` in the task process that raises `AirflowTaskTimeout` inside `execute`, wherever it happens to be (normally blocked reading the log stream) [source]. The exception first unwinds through the operator's `finally` block, and only then reaches the task runner's `except AirflowTaskTimeout: task.on_kill()`. The order matters. [tested] on both installs with a 3 second timeout:

| `auto_remove` | What happens | Container afterwards |
|---|---|---|
| `"never"` | `finally` does nothing; `on_kill` stops the container (SIGTERM, 10 s, SIGKILL). Task fails with `AirflowTaskTimeout`. | Exited (7 if it handled TERM, 137 if not), not removed |
| `"success"` | `finally` calls `remove_container` on a running container, which raises `409 Conflict`. That exception replaces `AirflowTaskTimeout`, so the task runner's handler does not match and `on_kill` is never called. Task fails with `APIError`. | **Still running** |
| `"force"` | `finally` force-removes the running container (immediate SIGKILL, no SIGTERM, no grace). `on_kill` then calls `stop` on a container that is gone and raises `404 NotFound`. Task fails with `NotFound`. | Gone |

In all three cases the task ends failed or up for retry, because every one of those exceptions is retry-eligible [source]. But:

- With `"success"` the orphaned container keeps working against the target while Airflow starts a retry. For scoot that means two runs loading the same pipeline at once.
- With `"force"` scoot gets no chance to clean up on timeout.
- Only `"never"` gives a graceful stop on timeout, at the price of leaving stopped containers behind.

This is the same in provider 4.4.2 and 4.6.1. The 4.5.7 `on_kill` fix does not change it because the ordering problem is in `execute`'s `finally`.

From Airflow 3.4.0 the supervisor also enforces the timeout from outside: if the task process has not reported a terminal state `killed_task_cleanup_time` seconds after `execution_timeout`, it is sent SIGTERM ([main `supervisor.py`](https://github.com/apache/airflow/blob/3.4.1/task-sdk/src/airflow/sdk/execution_time/supervisor.py)) [source; not tested].

### 6.4 Kill from the UI, API or a failed heartbeat

When the API server answers a heartbeat with 404 or 409 (the task instance was marked failed or success, cleared, or deleted), the supervisor logs "Server indicated the task shouldn't be running anymore" and calls `self.kill(signal.SIGTERM, force=True)` ([3.0.0 `supervisor.py` L924-937](https://github.com/apache/airflow/blob/3.0.0/task-sdk/src/airflow/sdk/execution_time/supervisor.py#L924-L937)). `kill` sends SIGTERM to the task process, waits `escalation_delay` seconds, then sends SIGKILL ([L589-646](https://github.com/apache/airflow/blob/3.0.0/task-sdk/src/airflow/sdk/execution_time/supervisor.py#L589-L646)) [source].

- **Airflow 3.0.0 to 3.3.x:** `escalation_delay` is the hard-coded default of 5.0 seconds. `[core] killed_task_cleanup_time` exists in the config but the supervisor does not read it.
- **Airflow 3.4.0 onward:** `escalation_delay=KILLED_TASK_CLEANUP_TIME`, default 60 seconds.
- Airflow 2.11 used `killed_task_cleanup_time` (60 s) here as well, so the 5 second window is specific to 3.0 to 3.3.

On 3.0.4 and later the SIGTERM handler runs `on_kill` inside the task process, which blocks in `cli.stop` until the container exits. [tested] by sending SIGTERM to a process with the same handler installed:

- Container handles TERM: `stop` returns in under a second, the log stream closes, `execute` raises `DockerContainerFailedException({'StatusCode': 7})`, the `finally` removal runs. Clean.
- Container ignores TERM: `stop` returns after 10 seconds with exit 137.

Combining the two clocks [inferred, not tested with a live supervisor]: on Airflow 3.0.4 to 3.3 a container that takes longer than 5 seconds to exit outlives the task process. The daemon still finishes the stop at 10 seconds, but the task process has been SIGKILLed mid-call, so the `auto_remove` cleanup never runs and the stopped container is left behind, along with its fixed name if one was set. A scoot that exits within about 5 seconds of SIGTERM avoids this on every version from 3.0.4.

One further difference between provider versions [tested]: with `auto_remove="force"`, provider 4.5.7+ removes the container inside `on_kill`, after which the main flow's `wait` raises `404 NotFound` instead of the container-failed exception. The task still fails; only the error text differs.

### 6.5 Worker loss

If the worker or supervisor process itself dies (host reboot of an Airflow container, OOM, SIGKILL), nothing calls `on_kill`. The container is a child of the Docker daemon, not of Airflow, so it keeps running [inferred]. The scheduler eventually fails the task instance on heartbeat timeout and may retry it while the first container is still loading. Scoot cannot rely on Airflow for mutual exclusion.

---

## 7. XCom from the container

The operator's return value becomes the `return_value` XCom when `do_xcom_push` is true, which is the `BaseOperator` default [source: [`bases/operator.py`](https://github.com/apache/airflow/blob/3.0.0/task-sdk/src/airflow/sdk/bases/operator.py)], [tested: `o.do_xcom_push` is `True` on a default-constructed operator]. Logic at [L447-459](https://github.com/apache/airflow/blob/providers-docker/4.6.1/providers/docker/src/airflow/providers/docker/operators/docker.py#L447-L459):

1. If `retrieve_output=True`: copy the file at `retrieve_output_path` out of the stopped container with `get_archive` and `pickle.load` it. A missing file gives `None` (the `APIError` is swallowed); an empty file gives `None`. The format is Python pickle only, which is awkward for a Go binary and executes arbitrary pickle content from the image on the worker.
2. Otherwise, if `do_xcom_push`: the last line of merged output as a string, or with `xcom_all=True` the list of all lines. No output gives `None` and no XCom.

Points for scoot:

- By default the final line scoot prints, on either stream, is written to the metadata database on every successful run. If the last line is a JSON log record, that record is the XCom [tested]. This can be used deliberately (print a one-line JSON run summary last) or switched off with `do_xcom_push=False`.
- "Last line" is by arrival order on the merged stream, so with two streams it is not reliably the last line the program wrote [tested: on the old install the stderr line was returned as the XCom although stdout was written after it].
- On providers before 4.5.1 the elements are chunks, not lines: `xcom_all=True` returned `['one\ntwo\nthree']` on the old install and `['one', 'two', 'three']` on the new, and the "last line" can be a multi-line chunk or a fragment of a line [tested].
- No XCom is pushed on failure or skip; the exception is raised first.
- `xcom_all=True` stores the entire output in the metadata database.

---

## 8. Docker socket specifics

- **`docker_url`** defaults to the `DOCKER_HOST` environment variable of the worker, else `unix://var/run/docker.sock` ([L294](https://github.com/apache/airflow/blob/providers-docker/4.6.1/providers/docker/src/airflow/providers/docker/operators/docker.py#L294)); a list of URLs is tried in order ([`hooks/docker.py` L139-160](https://github.com/apache/airflow/blob/providers-docker/4.6.1/providers/docker/src/airflow/providers/docker/hooks/docker.py#L139-L160)) [source]. It is not a template field. The `DOCKER_HOST` fallback dates from provider 3.10.0 [changelog].
- **Socket access is root-equivalent** on the host, as README section 7 already notes. It also means every environment variable of every scoot container is readable through `docker inspect` by whoever holds the socket, including the Airflow worker.
- **`mount_tmp_dir`** defaults to `True`. The operator creates a temporary directory on the *worker's* filesystem (`TemporaryDirectory(prefix="airflowtmp", dir=host_tmp_dir)`), bind-mounts it at `tmp_dir` (default `/tmp/airflow`) and sets `AIRFLOW_TMP_DIR` in the container ([L368-393](https://github.com/apache/airflow/blob/providers-docker/4.6.1/providers/docker/src/airflow/providers/docker/operators/docker.py#L368-L393)) [source]. [tested] with a worker and daemon on the same filesystem: the mount works and the directory is deleted after the run.
- If Airflow itself runs in a container with the socket mounted, that path does not exist on the Docker host. The daemon rejects the mount, the operator catches the `APIError` if it mentions the path, logs a warning ("Using remote engine or docker-in-docker and mounting temporary volume from host is not supported. Falling back to `mount_tmp_dir=False` mode") and retries without the mount and without `AIRFLOW_TMP_DIR` [source; docs: class docstring]. The docstring's advice is to set `mount_tmp_dir=False` in that setup. Scoot has no use for the directory, so `mount_tmp_dir=False` is the simple choice either way.
- **Bind mount sources are host paths.** The same reasoning applies to `mounts`: `source` is interpreted by the daemon, so a secrets file must exist at that path on the Docker host.
- **Image pull.** The image is pulled only if absent locally, or always with `force_pull=True` ([L498-516](https://github.com/apache/airflow/blob/providers-docker/4.6.1/providers/docker/src/airflow/providers/docker/operators/docker.py#L498-L516)). A locally present mutable tag is never refreshed by default.
- **Resources.** `cpus` defaults to 1.0 and is passed as CPU *shares* (`cpu_shares=round(cpus * 1024)`), a relative weight, not a cap. `mem_limit` is unset by default. `network_mode` defaults to the daemon's default bridge.
- **`timeout`** (default 60 s) bounds individual Docker API calls such as create and start, not the container's run time (section 5.1).

---

## 9. Airflow 2 to 3 differences for this operator

The operator's own code is the same package for both (provider 4.x supports Airflow 2.11 and 3.x in one codebase). The differences come from the runtime around it.

| Area | Airflow 2.11 | Airflow 3 |
|---|---|---|
| Task execution | Task process talks to the metadata database | Task runs under the Task SDK supervisor; "all runtime interactions (state transitions, heartbeats, XComs, and resource fetching) are handled through a dedicated Task Execution API" [docs: [Upgrading to Airflow 3](https://airflow.apache.org/docs/apache-airflow/stable/installation/upgrading_to_airflow3.html)] |
| `on_kill` on timeout | Called | Not called in 3.0.0 and 3.0.1; called from 3.0.2 |
| `on_kill` on external kill | Called from the SIGTERM handler | Not called in 3.0.0 to 3.0.3; called from 3.0.4 |
| Grace before the task process is SIGKILLed | `killed_task_cleanup_time`, 60 s | 5 s hard-coded in 3.0 to 3.3; `killed_task_cleanup_time` from 3.4.0 |
| Rendered field redaction | In the task process, which knows the fetched secrets | By key name on the API server in all versions; by value in the worker only from 3.1.4 |
| Task log format | Plain text lines | structlog JSON lines; the container line is the `event` string |
| Provider parameters | Older DAGs written against provider 3.x may use `skip_exit_code` | Provider 4.0.0 removed `skip_exit_code` (use `skip_on_exit_code`) [changelog]; in 4.x `auto_remove` must be `"never"`, `"success"` or `"force"` [source]. This is a provider 3 to 4 change, not strictly an Airflow one |
| Imports in DAG files | `airflow.models`, `airflow.decorators` | `airflow.sdk` is the new import path for DAG authoring [docs]; the operator's own path `airflow.providers.docker.operators.docker.DockerOperator` is unchanged [source] |

The exit-code mapping, environment handling, XCom behaviour and log-line handling are properties of the provider version, not of Airflow 2 versus 3.

---

## 10. Implications for scoot

These follow from the findings; they are suggestions for the decisions, not decisions.

**Secrets**

- Environment variables are acceptable only if `docker inspect` exposure on the host is acceptable. If they are used, name them with a sensitive keyword (`..._PASSWORD`, `..._SECRET`, `..._TOKEN`) so key-name redaction covers every Airflow 3 version, and never put a credential in `command` or in a single DSN variable with a neutral name.
- A bind-mounted credentials file read by scoot keeps secrets out of `Config.Env`, the rendered fields and the Airflow database altogether, and gives the same mechanism for Airflow runs and developer runs. It moves the problem to file permissions on the host.
- Avoid `env_file` for secrets.
- Scoot should never log credential values or full connection strings; Airflow's masker only catches values that passed through an Airflow Connection or Variable.

**Logging**

- Write all log output to a single stream. One JSON object per line, one `write` per line.
- Keep lines short, well under 16 KB, so they survive providers older than 4.5.1. Truncate or summarise long SQL and error payloads.
- Do not depend on trailing whitespace, on a `\r`, or on stdout/stderr distinction. Do not start a line with `::`.
- Decide what the last line is. Either make it a deliberate one-line run summary (it becomes the XCom) or have the DAG set `do_xcom_push=False`.
- Find out the production provider version; if it is older than 4.5.1, upgrading the provider is the fix for line splitting.

**Exit codes**

- Three meanings are available: 0, one or more "skip" codes, and failure. A design with a dedicated "nothing to do" code maps onto `skip_on_exit_code`, but note that skipped propagates to downstream tasks under the default trigger rule.
- Keep scoot's codes below 126 so they cannot be confused with shell conventions (126, 127) or signal deaths (128 + n; 137 SIGKILL or OOM, 143 SIGTERM).
- No exit code can suppress Airflow retries. "Do not retry" has to be expressed by `retries=0` or by scoot making the retry a cheap no-op, which the state-on-target design already aims for.

**Shutdown**

- Handle SIGTERM explicitly (scoot is PID 1) and exit within about 5 seconds.
- Assume a second scoot can start while the first is still running: after a timeout with `auto_remove="success"`, after worker loss, or on Airflow 3.0.0 to 3.0.3 after any kill. Scoot needs its own per-pipeline lock on the target.
- For the DAG: `mount_tmp_dir=False`; no fixed `container_name` (or include the try number); avoid `auto_remove="success"` together with `execution_timeout`.

---

## 11. Not verified

- The production Airflow and provider versions. Everything version-dependent above needs checking against them (`airflow version`, `airflow providers list`).
- End-to-end behaviour under a real scheduler, API server and supervisor. The kill and timeout tests reproduced the task runner's two wrappers by hand around the real operator; the supervisor's 5 second escalation and its interaction with the 10 second Docker stop are from source reading only.
- The Airflow 3.0.0 to 3.0.3 "container keeps running after kill" behaviour is from source reading (no `on_kill` call exists in those versions), not from running those versions.
- Clear-text storage of value-only secrets in rendered fields on 3.0.0 to 3.1.3 is from source reading, not from inspecting a live Rendered Templates view.
- How the Airflow 3 UI displays a container line that is itself JSON, the `::group::` handling of container lines, and the effect of remote log handlers.
- How `private_environment` behaves when built from worker environment variables at parse time in a real deployment.
- Behaviour of a Go binary's unbuffered single-`write` lines under burst on providers older than 4.5.1 (the burst test used a block-buffered writer).
- Rootless Docker, a TCP `docker_url` with TLS, and remote daemons were not examined beyond the `mount_tmp_dir` fallback.
- Whether Airflow in production runs on the host or in a container, which decides whether `mount_tmp_dir` and bind-mount paths line up.

---

## 12. Sources

Primary sources used, all first-party:

- DockerOperator source at tags `providers-docker/4.3.1` to `4.6.1`: <https://github.com/apache/airflow/blob/providers-docker/4.6.1/providers/docker/src/airflow/providers/docker/operators/docker.py>
- DockerHook source: <https://github.com/apache/airflow/blob/providers-docker/4.6.1/providers/docker/src/airflow/providers/docker/hooks/docker.py>
- Provider exceptions: <https://github.com/apache/airflow/blob/providers-docker/4.6.1/providers/docker/src/airflow/providers/docker/exceptions.py>
- Provider changelog: <https://airflow.apache.org/docs/apache-airflow-providers-docker/stable/changelog.html>
- DockerOperator API documentation: <https://airflow.apache.org/docs/apache-airflow-providers-docker/stable/_api/airflow/providers/docker/operators/docker/index.html>
- Task SDK task runner and supervisor at Airflow tags 3.0.0 to 3.4.1: <https://github.com/apache/airflow/tree/3.0.0/task-sdk/src/airflow/sdk/execution_time>
- Rendered fields model and serialisation helper: <https://github.com/apache/airflow/blob/3.0.0/airflow-core/src/airflow/models/renderedtifields.py>, <https://github.com/apache/airflow/blob/3.0.0/airflow-core/src/airflow/serialization/helpers.py>
- Airflow 2.11 task instance for comparison: <https://github.com/apache/airflow/blob/2.11.0/airflow/models/taskinstance.py>
- Airflow constraints files: `https://raw.githubusercontent.com/apache/airflow/constraints-<version>/constraints-3.12.txt`
- Airflow docs: [Masking sensitive data](https://airflow.apache.org/docs/apache-airflow/stable/security/secrets/mask-sensitive-values.html), [Secrets Backend](https://airflow.apache.org/docs/apache-airflow/stable/security/secrets/secrets-backend/index.html), [Templates reference](https://airflow.apache.org/docs/apache-airflow/stable/templates-ref.html), [Upgrading to Airflow 3](https://airflow.apache.org/docs/apache-airflow/stable/installation/upgrading_to_airflow3.html)
- docker-py 7.1.0: <https://github.com/docker/docker-py/blob/7.1.0/docker/api/container.py>, <https://github.com/docker/docker-py/blob/7.1.0/docker/utils/socket.py>
- Docker docs: [docker container stop](https://docs.docker.com/reference/cli/docker/container/stop/)
- Moby daemon stop: <https://github.com/moby/moby/blob/master/daemon/stop.go>
- Release dates from PyPI (`apache-airflow`, `apache-airflow-providers-docker`).
