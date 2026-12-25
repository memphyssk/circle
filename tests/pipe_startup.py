"""One standalone test, no browser, network provider, credential or login needed."""
import json
import os
from pathlib import Path
import subprocess as sp
import tempfile
here=Path(__file__).resolve().parent
import sys
helper=Path(sys.argv[1]).resolve() if len(sys.argv)>1 else here.parent/'dist/Circle.app/Contents/Helpers/circle'
assert helper.is_file()
with tempfile.TemporaryDirectory(dir=here) as work:
    private=Path(work)/'profile'
    private.mkdir(mode=0o700)
    env={"PATH":os.environ["PATH"],"TMPDIR":work,"CIRCLE_HOME":str(private),"HOME":work,"LC_ALL":"C"}
    c=Path(work)/"frames"
    sp.run(["cc","-Wall","-Wextra","-Werror","-std=c11","-pthread","-O2",str(here/"frames.c"),"-o",str(c)],check=True,env=env)
    sp.run([c],check=True,env=env,timeout=15)
    for check in ("empty","reopen"):
        p=sp.Popen([helper],stdin=sp.PIPE,stdout=sp.PIPE,stderr=sp.DEVNULL,env=env)
        try:
            fds=(p.stdin.fileno(),p.stdout.fileno())
            output=sp.run([c,*map(str,fds)],env=env,pass_fds=fds,stdout=sp.PIPE,timeout=15,check=True)
            assert p.poll() is None, "Helper reached EOF instead of staying open."
            frames=[json.loads(line) for line in output.stdout.splitlines()]
            events=[f["event"] for f in frames if "event" in f]
            assert events[:2]==["status","changed"] and not set(events)-{"status","changed","notice"},events
            replies=[f for f in frames if "id" in f]
            assert [r["id"] for r in replies]==["probe-1","probe-2"]
            for reply in replies:
                assert not reply.get("error")
                state=reply["result"]
                assert state["Live"] and not state["Cards"] and not state["Jobs"]
                assert not any(state["Config"].get(x) for x in ("Bridge","AI","Account","Email","XAccount"))
            print(f"PASS {check}: two complete state responses while stdin/stdout remained open. Events {events}. First JSON line {next(len(x) for x in output.stdout.splitlines() if b'probe-1' in x)} bytes.")
            p.stdin.close()
            assert p.wait(8)==0
        finally:
            if p.poll() is None:
                p.kill()
                p.wait()
            p.stdout.close()
            p.stdin.close()
