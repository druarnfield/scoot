"""Probe DockerOperator behaviour directly (no scheduler). Throwaway research script."""
from __future__ import annotations

import json
import os
import signal
import subprocess
import sys
import threading
import time

import airflow
import airflow.providers.docker.operators.docker as m
from airflow.providers.docker import __version__ as pv
from airflow.providers.docker.operators.docker import DockerOperator

try:
    from airflow.sdk.exceptions import AirflowTaskTimeout  # noqa: F401
except Exception:  # pragma: no cover
    pass
from airflow.exceptions import AirflowTaskTimeout  # noqa: F811

try:
    from airflow.sdk.execution_time.timeout import timeout
except Exception:
    from airflow.utils.timeout import timeout

IMAGE = "busybox:1.36"
PREFIX = f"scootprobe-{os.getpid()}"
print(f"### airflow {airflow.__version__} provider {pv}")

records: list[str] = []


class Rec:
    def info(self, fmt, *a, **k):
        records.append(fmt % a if a else fmt)

    warning = error = debug = info


orig = m.fetch_logs
m.fetch_logs = lambda stream, log: orig(stream, Rec())


def state(name):
    out = subprocess.run(
        ["docker", "ps", "-a", "--filter", f"name=^{name}$", "--format", "{{.State}} {{.Status}}"],
        capture_output=True,
        text=True,
    ).stdout.strip()
    return out or "GONE"


def rm(name):
    subprocess.run(["docker", "rm", "-f", name], capture_output=True)


def op(name, cmd, **kw):
    kw.setdefault("mount_tmp_dir", False)
    return DockerOperator(task_id=name, image=IMAGE, container_name=name, command=["sh", "-c", cmd], **kw)


# ---------------------------------------------------------------- A: log handling
print("\n== A: log handling")
records.clear()
name = f"{PREFIX}-a"
cmd = (
    r"""big=$(head -c 200000 /dev/zero | tr '\0' x); """
    r"""printf '{"level":"info","msg":"start"}\n'; """
    r"""printf '{"level":"info","big":"%s"}\n' "$big"; """
    r"""printf '{"level":"error","msg":"on stderr"}\n' >&2; """
    r"""printf '  leading and trailing   \n'; """
    r"""printf 'a\n\nb\n'; """
    r"""printf 'bad byte \377 here\n'; """
    r"""printf 'cr line\r\n'; """
    r"""printf '{"level":"info","msg":"last, no newline"}'"""
)
o = op(name, cmd)
ret = o.execute({})
print("log records:", len(records))
for r in records:
    shown = r if len(r) < 90 else f"{r[:40]}...<{len(r)} chars>"
    ok = ""
    if r.lstrip().startswith("{"):
        try:
            json.loads(r)
            ok = "  [valid JSON]"
        except Exception as e:
            ok = f"  [BROKEN JSON: {type(e).__name__}]"
    print("  ", repr(shown), ok)
print("return value (XCom return_value when do_xcom_push):", repr(ret)[:120])
print("do_xcom_push default:", o.do_xcom_push)
rm(name)

records.clear()
o = op(name, "echo one; echo two; echo three", xcom_all=True)
print("xcom_all=True ->", repr(o.execute({})))
rm(name)
o = op(name, "true")
print("no output ->", repr(o.execute({})))
rm(name)

# ---------------------------------------------------------------- B: exit codes
print("\n== B: exit codes")
for code, kw in [(3, {}), (99, {"skip_on_exit_code": 99}), (99, {"skip_on_exit_code": [98, 99]}), (0, {"skip_on_exit_code": 0})]:
    try:
        op(name, f"echo hi; exit {code}", **kw).execute({})
        print(f"exit {code} {kw}: returned normally")
    except BaseException as e:
        print(f"exit {code} {kw}: {type(e).__name__}({e}) mro={[c.__name__ for c in type(e).__mro__[1:4]]} logs={getattr(e, 'logs', None)}")
    print("   container after:", state(name))
    rm(name)
try:
    op(name, "kill -9 $$").execute({})
except BaseException as e:
    print("killed by SIGKILL inside:", type(e).__name__, e)
rm(name)

# ---------------------------------------------------------------- C: env
print("\n== C: env precedence")
records.clear()
o = op(
    name,
    "env | sort | grep -v '^PATH\\|^HOME\\|^HOSTNAME'",
    environment={"A": "from_environment", "B": "from_environment"},
    private_environment={"B": "from_private", "C": "from_private"},
    env_file="A=from_env_file\nD=from_env_file\n",
)
o.execute({})
print("  container env:", records)
print("  template_fields:", o.template_fields)
print("  attrs visible to templating:", {f: getattr(o, f) for f in ("environment", "env_file")})
insp = subprocess.run(["docker", "inspect", "--format", "{{json .Config.Env}}", name], capture_output=True, text=True).stdout.strip()
print("  docker inspect Config.Env:", insp)
rm(name)

# ---------------------------------------------------------------- D: execution_timeout path
print("\n== D: execution_timeout (task runner >= 3.0.2 does: except AirflowTaskTimeout: task.on_kill(); raise)")
GRACEFUL = "trap 'echo got TERM; exit 7' TERM; echo started; sleep 300 & wait"
STUBBORN = "trap '' TERM; echo started; sleep 300"
for label, cmd in [("graceful", GRACEFUL), ("ignores TERM", STUBBORN)]:
    for ar in ("never", "success", "force"):
        records.clear()
        o = op(name, cmd, auto_remove=ar)
        t0 = time.monotonic()
        outcome = ""
        try:
            try:
                with timeout(3):
                    o.execute({})
            except AirflowTaskTimeout:
                outcome += "AirflowTaskTimeout caught -> on_kill; "
                o.on_kill()
                raise
        except BaseException as e:
            outcome += f"final exception {type(e).__name__}: {str(e)[:110]}"
        dt = time.monotonic() - t0
        print(f"  [{label}] auto_remove={ar}: {dt:.1f}s; {outcome}")
        print(f"      container after: {state(name)}; lines={records}")
        rm(name)

# ---------------------------------------------------------------- E: SIGTERM path
print("\n== E: SIGTERM to task process (task runner >= 3.0.4 does: signal(SIGTERM, lambda: ti.task.on_kill()))")
for label, cmd in [("graceful", GRACEFUL), ("ignores TERM", STUBBORN)]:
    for ar in ("never", "force"):
        records.clear()
        o = op(name, cmd, auto_remove=ar)
        signal.signal(signal.SIGTERM, lambda s, f: o.on_kill())
        threading.Timer(3, lambda: os.kill(os.getpid(), signal.SIGTERM)).start()
        t0 = time.monotonic()
        try:
            r = o.execute({})
            outcome = f"returned {r!r}"
        except BaseException as e:
            outcome = f"exception {type(e).__name__}: {str(e)[:110]}"
        dt = time.monotonic() - t0
        print(f"  [{label}] auto_remove={ar}: {dt:.1f}s (signal at 3s); {outcome}")
        print(f"      container after: {state(name)}; lines={records}")
        rm(name)
        signal.signal(signal.SIGTERM, signal.SIG_DFL)

# ---------------------------------------------------------------- F: retry with fixed container name
print("\n== F: second attempt with same container_name while first container still exists (auto_remove=never)")
try:
    op(name, "exit 1").execute({})
except BaseException as e:
    print("  attempt 1:", type(e).__name__)
try:
    op(name, "exit 0").execute({})
    print("  attempt 2: ok")
except BaseException as e:
    print("  attempt 2:", type(e).__name__, str(e)[:160])
rm(name)

# ---------------------------------------------------------------- G: mount_tmp_dir default
print("\n== G: mount_tmp_dir default (socket is local here, so the bind mount works)")
records.clear()
o = DockerOperator(task_id="g", image=IMAGE, container_name=name, command=["sh", "-c", "echo AIRFLOW_TMP_DIR=$AIRFLOW_TMP_DIR; ls -ld /tmp/airflow"])
o.execute({})
print("  ", records, "docker_url:", o.docker_url)
rm(name)
sys.stdout.flush()
