"""Clean HTTPS/WSS installation test. Requires Docker, openssl and websockets 15."""
import ssl
import tempfile
from websockets.sync.client import connect
import base64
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

source, = sys.argv[1:]
project = "aui-https-" + secrets.token_hex(8)
env = dict(os.environ, APP_SECRET=secrets.token_hex(32),
           POSTGRES_PASSWORD=secrets.token_hex(24), TAG=source,
           REGISTRY="ansible-ui", WEB_PORT="127.0.0.1:0", COOKIE_SECURE="true",
           SEED_DEMO="false", METRICS_TOKEN=secrets.token_hex(32))
compose = ["docker", "compose", "--env-file", "/dev/null", "-p", project,
           "-f", str(Path(__file__).with_name("docker-compose.yml").resolve())]


def dc(*args, data=None):
    return subprocess.run(compose + list(args), env=env, input=data, check=True,
                          stdout=subprocess.PIPE, timeout=180).stdout


def start():
    dc("up", "-d", "--pull", "never", "--wait")
    addr = dc("port", "proxy", "443").decode().strip()
    assert addr.startswith("127.0.0.1:")
    url = "https://" + addr + "/api/"
    for _ in range(40):
        try:
            with client.open(url + "health", timeout=2) as res:
                assert res.status == 200
                return url
        except (urllib.error.URLError, ConnectionError):
            time.sleep(0.5)
    raise RuntimeError("HTTPS proxy unavailable")


def api(path, body=None, method=None):
    request = urllib.request.Request(base + path, json.dumps(body).encode() if body is not None else None,
                                     {"Content-Type": "application/json"}, method=method)
    with client.open(request, timeout=30) as response:
        return json.loads(response.read() or "null")


def wait(run, expected):
    for _ in range(60):
        status = api("runs/" + run)["run"]["status"]
        if status in ("success", "failed", "canceled"):
            assert status == expected, status
            return api("runs/" + run + "/log")["output"]
        time.sleep(1)
    raise RuntimeError("Run timeout")


scratch = tempfile.TemporaryDirectory()
root = Path(scratch.name)
cert = root / "localhost.crt"
subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
                "-subj", "/CN=localhost", "-addext", "subjectAltName=IP:127.0.0.1,DNS:proxy",
                "-keyout", str(root / "localhost.key"), "-out", str(cert)], check=True,
               stderr=subprocess.DEVNULL)
(root / "default.conf").write_text("""
server {
    listen 443 ssl;
    ssl_certificate /etc/nginx/conf.d/localhost.crt;
    ssl_certificate_key /etc/nginx/conf.d/localhost.key;
    location / {
        proxy_pass http://api:8080;
        proxy_http_version 1.1;
        proxy_set_header Host $http_host;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
    }
}
""")
proxy = root / "proxy.json"
proxy.write_text(json.dumps({"services": {"proxy": {
    "image": "nginx:alpine", "depends_on": ["api"],
    "ports": ["127.0.0.1:0:443"], "volumes": [str(root) + ":/etc/nginx/conf.d:ro"]
}}}))
if os.getenv("VERIFY_RUNNERS") == "1":
    from verify_runners import configure
    configure(proxy, source)
if os.getenv("VERIFY_PULP")=="1":
    from verify_pulp import configure
    configure(root,proxy,source)
compose.extend(["-f", str(proxy)])
tls = ssl.create_default_context(cafile=str(cert))
jar = urllib.request.HTTPCookieProcessor()
client = urllib.request.build_opener(urllib.request.ProxyHandler({}), jar,
                                     urllib.request.HTTPSHandler(context=tls))
try:
    base = start()
    api("auth/setup", {"username": "admin", "password": secrets.token_urlsafe(24)})
    key = api("auth/status")["pendingFactor"]["secret"]
    digest = hmac.digest(base64.b32decode(key + "=" * (-len(key) % 8)),
                         int(time.time() // 30).to_bytes(8, "big"), "sha1")
    i = digest[-1] & 15
    code = (int.from_bytes(digest[i:i+4], "big") & 0x7fffffff) % 1000000
    api("auth/verify", {"code": f"{code:06d}"})
    assert not api("projects")
    pid = api("projects", {"name": "First run"})["id"]
    for path, content in (
        ("inventory.ini", "localhost ansible_connection=local\n"),
        ("first.yml", """
- hosts: localhost
  gather_facts: false
  tasks:
    - name: First run
      ansible.builtin.debug:
        msg: live-stream-confirmed
    - name: Keep the stream open
      ansible.builtin.pause:
        seconds: 4
"""),
    ):
        assert api("projects/" + pid + "/file", {"path": path, "content": content}, "PUT")["saved"]
    for paused in (True, False):
        api("settings/maintenance", {"paused": paused}, "PUT")
        assert api("settings/maintenance")["paused"] is paused
    # Subscribe before dispatch so the database-backed viewer must receive
    # the first task even while the next task is silent.
    api("settings/maintenance", {"paused": True}, "PUT")
    rid = api("runs", {"projectId": pid, "playbook": "first.yml"})["id"]
    origin = base.removesuffix("/api/")
    req = urllib.request.Request(base + "projects")
    jar.cookiejar.add_cookie_header(req)
    assert req.get_header("Cookie") and any(c.secure for c in jar.cookiejar)
    stream = b""
    live = False
    with connect("wss" + origin[5:] + "/ws/runs/" + rid, ssl=tls, origin=origin,
                 additional_headers={"Cookie": req.get_header("Cookie")}, proxy=None) as conn:
        initial = json.loads(conn.recv(timeout=30))
        assert initial["type"] == "status" and initial["status"] == "queued"
        api("settings/maintenance", {"paused": False}, "PUT")
        while True:
            frame = conn.recv(timeout=30)
            if isinstance(frame, bytes):
                stream += frame
                if not live and b"live-stream-confirmed" in stream:
                    live = api("runs/" + rid)["run"]["status"] == "running"
            elif json.loads(frame)["type"] == "end":
                break
    assert live
    result = wait(rid, "success")
    assert "PLAY RECAP" in result and "live-stream-confirmed" in result
    assert api("runs/" + rid)["run"]["stats"]["hosts"] == 1
    if os.getenv("VERIFY_PULP")=="1":
        from verify_pulp import verify
        verify(api,wait,pid)
    if os.getenv("VERIFY_RESILIENCE") == "1":
        from verify_resilience import verify
        verify(api, wait, pid, dc)
    if os.getenv("VERIFY_GALAXY") == "1":
        from verify_cache import verify
        verify(api, wait, pid, dc)
    if os.getenv("VERIFY_SCHEDULES") == "1":
        from verify_schedules import verify
        verify(api, wait, pid, dc, start)
    if os.getenv("VERIFY_DAILY") == "1":
        from verify_daily import verify
        verify(api, wait, pid, rid)
    if os.getenv("VERIFY_RUNNERS") == "1":
        from verify_runners import verify
        verify(api, dc, wait, client, base, env["METRICS_TOKEN"])
    if os.getenv("VERIFY_STORAGE") == "1":
        assert not api("settings/preflight")["storage"]["fresh"]
        now = int(time.time())
        sample = dict(schemaVersion=1, observedAt=now, backupAt=now-120, unknown=[],
                      filesystems=[dict(roles=["docker", "data", "database", "backups"], freeBytes=60, totalBytes=100),
                                   dict(roles=["containerd"], freeBytes=1, totalBytes=100)])
        def inject():
            dc("exec", "-T", "-u", "0", "api", "sh", "-ec",
               "mkdir -p /run/ansible-ui-storage; cat >/run/ansible-ui-storage/status.json",
               data=json.dumps(sample).encode())
        inject()
        api("settings/monitoring", dict(mode="stdout", groups=["settings"], zabbix=True), "PUT")
        def read_metrics(path):
            req = urllib.request.Request(base.removesuffix("api/") + path,
                                         headers={"Authorization": "Bearer " + env["METRICS_TOKEN"]})
            with client.open(req, timeout=5) as res:
                return res.read().decode()
        for result in (api("settings/preflight")["storage"], json.loads(read_metrics("metrics/zabbix"))["storage"]):
            assert result["backupAgeSeconds"] >= 120
            assert [fs["low"] for fs in result["filesystems"]] == [0, 1]
        assert 'ansibleui_storage_low{roles="containerd"} 1' in read_metrics("metrics")
        sample["observedAt"] -= 901
        sample["backupAt"] = None
        inject()
        assert "ansibleui_storage_fresh 0" in read_metrics("metrics")
        print("PASS storage preflight and protected exports")
    if os.getenv("VERIFY_INCIDENTS") == "1":
        from verify_incidents import verify
        verify(api, wait, pid)
    if os.getenv("VERIFY_STAGES") == "1":
        from verify_stages import verify
        verify(api, pid, dc, start)
    if os.getenv("VERIFY_APPROVAL") == "1":
        from verify_approval import verify
        verify(api, dc, wait, base, tls, start)
    if os.getenv("VERIFY_INVENTORY") == "1":
        from verify_inventory import verify
        verify(api, wait, pid)
    if os.getenv("VERIFY_CALENDAR"):
        from verify_calendar import verify
        verify(api, wait, pid)
    if os.getenv("VERIFY_REPORT") == "1":
        from verify_reports import verify
        verify(api, pid, dc, client, base, wait)
    print("PASS clean HTTPS, secure cookie, no demo, dispatch switch, live WSS, recap and saved log")
finally:
    dc("down", "-v")
    scratch.cleanup()
