"""Disposable Compose recovery rehearsal. Never reads an existing installation."""
import base64
import datetime
import hmac
import json
import os
from pathlib import Path
import secrets
import subprocess
import sys
import time
import urllib.request

if not __debug__:
    raise SystemExit("Run without Python optimization")

source, target = sys.argv[1:]
project = "aui-drill-" + secrets.token_hex(8)
env = dict(os.environ, APP_SECRET=secrets.token_hex(32),
           POSTGRES_PASSWORD=secrets.token_hex(24), TAG=source,
           REGISTRY="ansible-ui", WEB_PORT="127.0.0.1:0", COOKIE_SECURE="false",
           SEED_DEMO="true", METRICS_TOKEN=secrets.token_hex(32))
compose = ["docker", "compose", "--env-file", "/dev/null", "-p", project,
           "-f", str(Path(__file__).with_name("docker-compose.yml").resolve())]


def dc(*args, data=None):
    return subprocess.run(compose + list(args), env=env, input=data, check=True,
                          stdout=subprocess.PIPE, timeout=180).stdout


def start():
    dc("up", "-d", "--pull", "never", "--wait")
    addr = dc("port", "api", "8080").decode().strip()
    assert addr.startswith("127.0.0.1:")
    return "http://" + addr + "/api/"


client = urllib.request.build_opener(urllib.request.ProxyHandler({}), urllib.request.HTTPCookieProcessor())


def api(path, body=None, method=None):
    request = urllib.request.Request(base + path, json.dumps(body).encode() if body is not None else None,
                                     {"Content-Type": "application/json"}, method=method)
    with client.open(request, timeout=30) as response:
        return json.load(response)


def wait(run, expected):
    for _ in range(60):
        status = api("runs/" + run)["run"]["status"]
        if status in ("success", "failed", "canceled"):
            assert status == expected, status
            return api("runs/" + run + "/log")["output"]
        time.sleep(1)
    raise RuntimeError("Run timeout")


def enroll():
    key = api("auth/status")["pendingFactor"]["secret"]
    digest = hmac.digest(base64.b32decode(key + "=" * (-len(key) % 8)),
                         int(time.time() // 30).to_bytes(8, "big"), "sha1")
    i = digest[-1] & 15
    code = (int.from_bytes(digest[i:i+4], "big") & 0x7fffffff) % 1000000
    api("auth/verify", {"code": f"{code:06d}"})


def sign_in_operator():
    global client
    client = urllib.request.build_opener(urllib.request.ProxyHandler({}), urllib.request.HTTPCookieProcessor())
    api("auth/login", {"username": "operator", "password": operator_password})
    enroll()
    user = api("auth/status")["user"]
    assert user["username"] == "operator" and user["role"] == "admin"


try:
    base = start()
    api("auth/setup", {"username": "admin", "password": secrets.token_urlsafe(24)})
    enroll()
    operator_password = secrets.token_urlsafe(24)
    api("users", {"username": "operator", "role": "admin", "password": operator_password})
    pid = api("projects")[0]["id"]
    password = secrets.token_hex(32)
    cred = api("credentials", {"type": "vault", "name": "Disposable drill", "vaultPassword": password})
    dc("exec", "-T", "runner", "sh", "-ec", """
        umask 077
        cd /data/projects/demo
        pwdfile=$(mktemp)
        trap 'rm -f "$pwdfile"' EXIT
        cat > "$pwdfile"
        cat > recovery.yml <<'EOF'
- hosts: localhost
  gather_facts: false
  tasks:
    - name: Confirm recovered project
      ansible.builtin.debug:
        msg: restored-project-ok
EOF
        echo "[defaults]" > /tmp/drill.cfg
        ANSIBLE_CONFIG=/tmp/drill.cfg ansible-vault encrypt --vault-password-file "$pwdfile" recovery.yml
        cat > failure.yml <<'EOF'
- hosts: localhost
  gather_facts: false
  tasks:
    - name: Recovery drill marker
      ansible.builtin.fail:
        msg: expected-drill-failure
EOF
""", data=(password + "\n").encode())
    failed = api("runs", {"projectId": pid, "playbook": "failure.yml"})["id"]
    output = wait(failed, "failed")
    assert "expected-drill-failure" in output
    dc("stop", "runner", "api")
    dump = dc("exec", "-T", "db", "pg_dump", "-Fc", "-U", "ansible", "ansible_ui")
    tar = dc("run", "--rm", "--no-deps", "-T", "--entrypoint", "tar", "api", "-C", "/data", "-cf", "-", ".")
    dc("down", "-v")
    env.update(TAG=target, SEED_DEMO="false")
    dc("up", "-d", "--wait", "db")
    dc("exec", "-T", "db", "pg_restore", "-e", "-U", "ansible", "-d", "ansible_ui", data=dump)
    dc("run", "--rm", "--no-deps", "-T", "--entrypoint", "tar", "api", "-C", "/data", "-xf", "-", data=tar)
    base = start()
    sign_in_operator()
    assert api("runs/" + failed + "/log")["output"] == output
    path = "settings/maintenance"
    api(path, {"paused": True}, "PUT")
    spec = {"projectId": pid, "playbook": "recovery.yml", "vaultCredentialId": cred["id"]}
    queued = api("runs", spec)["id"]
    dc("restart", "api")
    base = start()
    state = api(path + "?runsDays=1&auditDays=1")
    assert state["paused"] and state["queued"] == 1 and not state["active"], state
    api(path, {"paused": False}, "PUT")
    assert "restored-project-ok" in wait(queued, "success")
    assert api("runs/" + queued)["run"]["inventoryName"] == "inventory.ini"
    if target != "v0.9.0":
        assert api(path)["paused"] is False
    print("PASS restored database, log, project, vault credential, restart, pause and resume")

    if os.getenv("VERIFY_RECOVERY") == "1":
        path = "settings/preflight"
        for _ in range(25):
            report = api(path)
            if report["runners"] and report["runners"][0]["compatibility"] == "match":
                break
            time.sleep(1)
        assert report["runners"][0]["version"] == report["apiVersion"]
        assert report["work"]["active"] == 0 and report["checks"] == []
        for kind, outcome in [("checksum","passed"), ("backup","passed"), ("restore","passed"), ("restore","failed")]:
            observed = datetime.datetime.now(datetime.timezone.utc).isoformat()
            result = api("settings/recovery", dict(kind=kind, version=report["apiVersion"],
                         outcome=outcome, observedAt=observed))
            assert result["actor"] == "operator"
            if kind == "checksum":
                assert [c["kind"] for c in api(path)["checks"]] == ["checksum"]
        dc("restart", "api")
        base = start()
        records = api(path)["checks"]
        assert [c["outcome"] for c in records if c["kind"]=="restore"] == ["failed","passed"]
        print("PASS second administrator, version compatibility and independent recovery records")

    # Roll back into clean volumes from the original backup, never in-place.
    dc("down", "-v")
    env.update(TAG=source)
    dc("up", "-d", "--wait", "db")
    dc("exec", "-T", "db", "pg_restore", "-e", "-U", "ansible", "-d", "ansible_ui", data=dump)
    dc("run", "--rm", "--no-deps", "-T", "--entrypoint", "tar", "api", "-C", "/data", "-xf", "-", data=tar)
    base = start()
    sign_in_operator()
    assert api("runs/" + failed + "/log")["output"] == output
    assert "restored-project-ok" in wait(api("runs", spec)["id"], "success")
    print("PASS original images and pre-upgrade data restored together")
finally:
    dc("down", "-v")
