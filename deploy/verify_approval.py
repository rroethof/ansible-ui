"""Disposable Git fixture and two independent browser sessions."""
import base64
import hmac
import json
import secrets
import time
import urllib.error
import urllib.request


def verify(api, dc, wait, base, tls):
    def denied(call, status):
        try:
            call()
        except urllib.error.HTTPError as error:
            assert error.code == status, error.code
            return
        raise AssertionError("request should have been rejected")

    api("auth/profile", {"displayName": "  Alex Example "}, "PUT")
    user = api("auth/status")["user"]
    assert user["displayName"] == "Alex Example" and user["username"] == "admin"
    api("auth/profile", {"displayName": ""}, "PUT")
    assert not api("auth/status")["user"].get("displayName")
    password = secrets.token_urlsafe(24)
    api("users", dict(username="manager", role="admin", password=password))
    client = urllib.request.build_opener(urllib.request.ProxyHandler({}), urllib.request.HTTPCookieProcessor(),
                                         urllib.request.HTTPSHandler(context=tls))

    def other(path, data=None):
        request = urllib.request.Request(base + path, json.dumps(data).encode() if data is not None else None,
                                         {"Content-Type": "application/json"})
        with client.open(request, timeout=45) as response:
            return json.loads(response.read() or "null")

    other("auth/login", dict(username="manager", password=password))
    key = other("auth/status")["pendingFactor"]["secret"]
    digest = hmac.digest(base64.b32decode(key + "=" * (-len(key) % 8)),
                         int(time.time() // 30).to_bytes(8, "big"), "sha1")
    i = digest[-1] & 15
    code = (int.from_bytes(digest[i:i+4], "big") & 0x7fffffff) % 1000000
    other("auth/verify", {"code": f"{code:06d}"})
    dc("exec", "-T", "runner", "sh", "-ec", """
            git init -q -b main /tmp/fixture
            cd /tmp/fixture
            echo 'localhost ansible_connection=local' > lab.ini
            printf '%s\\n' '- hosts: localhost' '  gather_facts: false' '  tasks:' '    - debug: msg=ok' > check.yml
            git add .
            GIT_AUTHOR_DATE=2026-01-01T00:00:00Z GIT_COMMITTER_DATE=2026-01-01T00:00:00Z git -c user.email=lab@example.org -c user.name=Lab commit -qm fixture
            git update-server-info
        """)
    dc("exec","-T","-d","runner","python3","-m","http.server","8100","--directory","/tmp/fixture/.git")
    time.sleep(1)
    repo = api("repositories", dict(name="Lab", gitUrl="http://runner:8100/", branch="main"))
    sync = api("repositories/" + repo["id"] + "/sync", {})
    assert "commit" in sync, sync.get("error")
    pid = api("projects", dict(name="Lab", repositoryId=repo["id"]))["id"]
    inv = api("projects/" + pid + "/inventories",
              dict(name="Lab", content="lab.ini", type="file", runnerTag="default"))["id"]

    tpl = dict(name="Protected", projectId=pid, playbook="check.yml",
               inventoryId=inv, requiresApproval=True, prompts=dict(independent=True))
    path = "templates/" + api("templates", tpl)["id"]
    denied(lambda: api(path+"/run", {}), 403)

    def launch():
        preview = api(path+"/review", dict(review={}))
        assert preview["independent"] and preview["hosts"] == ["localhost"]
        review = dict(confirm=preview["fingerprint"], acceptUnknown=True,
                      reason="Maintenance", reference="TEST-123")
        run = api(path+"/run", dict(review=review))
        assert run["status"] == "awaiting" and run["commit"] == sync["commit"]
        return "runs/" + run["id"]

    job = launch()
    denied(lambda: api(job+"/approve", {}), 403)
    api(path, dict(tpl, name="Changed"), "PUT")
    denied(lambda: other(job+"/approve", {}), 409)
    assert api(job)["run"]["status"] == "canceled"
    job = launch()
    other(job+"/approve", {})
    denied(lambda: other(job+"/reject", {}), 409)
    wait(job.split("/")[1], "success")
    assert api(job)["run"]["source"]["approval"]["reviewer"] == "manager"
    job = launch()
    api("settings/maintenance", {"paused": True}, "PUT")
    other(job+"/approve", {})
    assert api(job)["run"]["status"] == "queued"
    reviewer = next(u for u in api("users") if u["username"] == "manager")
    api("users/"+reviewer["id"], dict(revision=reviewer["revision"], suspended=True), "PATCH")
    api("settings/maintenance", {"paused": False}, "PUT")
    wait(job.split("/")[1], "failed")
    print("PASS revoked reviewer blocked queued dispatch")
    print("PASS profile, self-approval denial, stale input, independent approval and dispatch")
