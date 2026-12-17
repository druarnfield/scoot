import os, sys, time, subprocess
from airflow.providers.docker.operators.docker import DockerOperator
name = f"scootprobe3-{os.getpid()}"
o = DockerOperator(task_id="t", image="busybox:1.36", container_name=name, command=["sh", "-c", "echo start; sleep 75; echo end"], mount_tmp_dir=False, timeout=int(sys.argv[1]))
t0 = time.monotonic()
try:
    print("RESULT returned", repr(o.execute({})), f"after {time.monotonic()-t0:.0f}s timeout={sys.argv[1]}")
except BaseException as e:
    print("RESULT exception", type(e).__name__, str(e)[:200], f"after {time.monotonic()-t0:.0f}s timeout={sys.argv[1]}")
print("RESULT container:", subprocess.run(["docker","ps","-a","--filter",f"name={name}","--format","{{.State}}"],capture_output=True,text=True).stdout.strip())
subprocess.run(["docker","rm","-f",name],capture_output=True)
