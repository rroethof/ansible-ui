"""Disposable stack only. Replace the Galaxy CLI in the ephemeral test container."""

import time

MOCK = r"""#!/usr/local/bin/python3
import hashlib,json,os,sys
from pathlib import Path
if "--version" in sys.argv:
    import subprocess
    print(subprocess.check_output(["/tmp/original-galaxy","--version"],text=True).replace("/tmp/original-galaxy","/usr/local/bin/ansible-galaxy"),end="")
    sys.exit(0)
with open("/tmp/requests","a") as f: f.write("install\n")
if Path("/tmp/outage").exists():
    print("HTTP Code: 503, Message: Service Unavailable")
    sys.exit(1)
root=Path(os.environ["ANSIBLE_COLLECTIONS_PATH"].split(":")[0])/"ansible_collections"/"mock"
for name in ["example","child"]:
    p=root/name
    p.mkdir(parents=True,exist_ok=True)
    index=b'{"files":[]}'
    (p/"FILES.json").write_bytes(index)
    (p/"MANIFEST.json").write_text(json.dumps(dict(
        collection_info=dict(name=name,namespace="mock",version="1.2.3",
            dependencies={"mock.child":">=1.0.0"} if name=="example" else {}),
        file_manifest_file=dict(chksum_sha256=hashlib.sha256(index).hexdigest()))))
"""


def verify(api, wait, pid, dc):
    def shell(script, data=None):
        return dc("exec", "-T", "-u", "0", "runner", "sh", "-ec", script, data=data)

    def mock():
        shell("cp /usr/local/bin/ansible-galaxy /tmp/original-galaxy; cat >/usr/local/bin/ansible-galaxy; chmod 755 /usr/local/bin/ansible-galaxy", MOCK.encode())

    def policy(mode):
        api("settings/galaxy", dict(policy=dict(mode=mode, projects={})), "PUT")

    def run(expected, ok=True):
        rid = api("runs", dict(projectId=pid, playbook="cache.yml"))["id"]
        try:
            output = wait(rid, "success" if ok else "failed")
        except AssertionError:
            print(api("runs/"+rid+"/log")["output"][-1000:])
            raise
        assert expected in output, output[-1000:]
        if not ok:
            assert "PLAY RECAP" not in output

    def write(path, content):
        api("projects/"+pid+"/file", dict(path=path,content=content), "PUT")

    mock()
    write("cache.yml","- hosts: localhost\n  gather_facts: false\n  tasks:\n    - debug: msg=cache-test\n")
    write("requirements.yml",'collections:\n  - name: mock.example\n    version: ">=1.0.0"\n')
    private=dict(serverUrl="https://galaxy.example.invalid/api/galaxy/",policy=dict(mode="prefer-cache",projects={}))
    api("settings/galaxy",dict(private,token="test-only"),"PUT")
    current=api("settings/galaxy")
    assert current["tokenSet"] and not current["token"]
    api("settings/galaxy",dict(private,keepToken=True),"PUT")
    api("settings/galaxy",dict(policy=dict(mode="prefer-cache",projects={},schedules={pid:"@warm"})),"PUT")
    for _ in range(90):
        if not api("settings/galaxy")["policy"].get("schedules"):
            break
        time.sleep(1)
    else:
        raise AssertionError("One-shot warm-up did not complete")
    run("Galaxy cache hit")
    def task(action):
        rid=api("settings/galaxy/tasks",dict(action=action,projectId=pid))["id"]
        output=wait(rid,"success")
        assert "without playbook execution" in output and "Playbook started" not in output
        return output
    assert "mock/child" in task("validate")
    dc("exec","-T","runner","sh","-ec","for f in /var/lib/aui-galaxy/*.bundle; do cp \"$f\" \"$f.import\"; done")
    task("import")
    task("pin")
    task("preview")
    task("unpin")
    task("refresh")
    task("rollback")
    shell("touch /tmp/outage")
    run("Galaxy cache hit")
    assert shell("wc -l </tmp/requests").strip() == b"2"
    policy("online")
    run("503",False)
    assert shell("wc -l </tmp/requests").strip() == b"5"
    policy("offline")
    dc("up","-d","--pull","never","--no-deps","--force-recreate","--wait","runner")
    mock()
    shell("touch /tmp/outage")
    run("Galaxy cache hit")
    dc("exec", "-T", "runner", "sh", "-ec", "test ! -e /tmp/requests; for f in /var/lib/aui-galaxy/*.bundle;do echo corrupt >>$f;done")
    run("untrusted",False)
    write("requirements.yml","collections:\n  - name: mock.other\n")
    run("offline Galaxy cache miss",False)
    shell("test ! -e /tmp/requests")
    print("PASS local Galaxy fixture, transitive versions, 503 retries, offline recreation and tampering")
