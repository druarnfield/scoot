"""Line integrity under bursts / large lines / mixed streams. Throwaway research script."""
from __future__ import annotations

import json
import os
import subprocess

import airflow
import airflow.providers.docker.operators.docker as m
from airflow.providers.docker import __version__ as pv
from airflow.providers.docker.operators.docker import DockerOperator

print(f"### airflow {airflow.__version__} provider {pv}")
records: list[str] = []


class Rec:
    def info(self, fmt, *a, **k):
        records.append(fmt % a if a else fmt)


orig = m.fetch_logs
m.fetch_logs = lambda stream, log: orig(stream, Rec())
name = f"scootprobe2-{os.getpid()}"


def run(label, cmd, expect):
    records.clear()
    o = DockerOperator(task_id="t", image="busybox:1.36", container_name=name, command=["sh", "-c", cmd], mount_tmp_dir=False, do_xcom_push=False)
    o.execute({})
    subprocess.run(["docker", "rm", "-f", name], capture_output=True)
    good = bad = 0
    for r in records:
        try:
            json.loads(r)
            good += 1
        except Exception:
            bad += 1
    print(f"{label}: expected {expect} JSON lines; got {len(records)} records, {good} valid, {bad} broken; max len {max(map(len, records))}")


# 20000 small lines (~110 bytes) written as fast as possible to stdout only
run("burst small stdout", r"""awk 'BEGIN{for(i=0;i<20000;i++) printf "{\"level\":\"info\",\"n\":%d,\"msg\":\"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx\"}\n", i}'""", 20000)
# same, but slowly: one line per 20ms, 100 lines
run("slow small stdout", r"""i=0; while [ $i -lt 100 ]; do printf '{"level":"info","n":%d}\n' $i; i=$((i+1)); sleep 0.02; done""", 100)
# large single lines on stdout only
for size in (4000, 16000, 40000, 200000):
    run(f"3 lines of {size} bytes stdout", f"""big=$(head -c {size} /dev/zero | tr '\\0' x); for i in 1 2 3; do printf '{{"big":"%s"}}\\n' "$big"; done""", 3)
# interleaved: burst on stdout while stderr also writes
run(
    "burst stdout + concurrent stderr",
    r"""(awk 'BEGIN{for(i=0;i<20000;i++) printf "{\"s\":\"out\",\"n\":%d,\"msg\":\"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx\"}\n", i}') & """
    r"""(awk 'BEGIN{for(i=0;i<20000;i++) printf "{\"s\":\"err\",\"n\":%d,\"msg\":\"yyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyy\"}\n", i}' >&2) & wait""",
    40000,
)
# same two writers but both on stderr (single stream, two processes, each write < PIPE_BUF? awk buffers 4k)
run(
    "slow alternating stdout/stderr small lines",
    r"""i=0; while [ $i -lt 100 ]; do printf '{"s":"out","n":%d}\n' $i; printf '{"s":"err","n":%d}\n' $i >&2; i=$((i+1)); sleep 0.02; done""",
    200,
)
