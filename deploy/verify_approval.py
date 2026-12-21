"""Disposable Git fixture and two independent browser sessions."""
import base64
import datetime
import hmac
import json
import secrets
import time
import urllib.error
import urllib.request


def verify(api, dc, wait, base, tls, start):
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
            for n in 0 1 2 3 4 5 6 7 8 9; do echo "lab$n ansible_connection=local"; done > ten.ini
            sed 's/hosts: localhost/hosts: all/' check.yml > ten.yml
            ln -s "$(command -v python3)" /tmp/lab-python
            sed -i '/^lab1 /s|$| ansible_python_interpreter=/tmp/lab-python|' ten.ini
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
    ten = api("projects/"+pid+"/inventories", dict(name="Ten", content="ten.ini", type="file"))["id"]
    task = api("templates", dict(tpl, name="Ten hosts", inventoryId=ten, playbook="ten.yml"))
    stages = "templates/"+task["id"]+"/stages"
    assert not api("projects/"+pid+"/workflows")
    preview = api(stages, {})
    hosts = ["lab"+str(i) for i in range(10)]
    assert preview["hosts"] == hosts and preview["independent"] and preview["revision"] == sync["commit"]
    body = dict(requestId=preview["requestId"], fingerprint=preview["fingerprint"],
                batches=[hosts[:2],hosts[2:5],hosts[5:]], reason="Stage test",
                deadline=(datetime.datetime.now(datetime.timezone.utc)+datetime.timedelta(minutes=30)).isoformat())
    def service_checks():
        def expect_plan(state):
            for _ in range(50):
                result = api(route)
                if result["status"] == state:
                    return result["steps"]
                time.sleep(.2)
            raise AssertionError(result["status"])

        def request(port):
            req = dict(body, requestId=api(stages, {})["requestId"], port=port,
                       recoveryId=path.split("/")[1])
            job = api(stages, req)
            other("runs/"+job["runId"]+"/approve", {})
            return job["runId"], "workflow-runs/"+job["id"]

        denied(lambda: api(stages, dict(body, port=65536)), 409)
        denied(lambda: api(stages, dict(body, port=8100, recoveryId="unknown")), 409)
        rid, route = request(8100)
        gate = route+"/continue"
        for index in (0, 1):
            output = wait(rid, "success")
            assert ("Verify TCP listener" in output) == (index == 0)
            steps = expect_plan("paused")
            assert steps[index]["batch"]["completed"] == hosts[:2]
            assert not steps[index+1].get("runId")
            if index == 1:
                dc("exec", "-T", "runner", "rm", "/tmp/lab-python")
            rid = api(gate, dict(previous=rid))["runId"]
        try:
            assert "lab1" in wait(rid, "failed")
            steps = expect_plan("failed")
            assert steps[2]["batch"]["failed"] == ["lab1"], steps[2]
            assert steps[2]["batch"]["completed"] == ["lab0"]
            report=api(route+"/report?format=json")
            assert report["revision"]==sync["commit"] and report["reviewedHosts"]==hosts
            assert report["summary"]["completed"]==hosts[:2] and report["summary"]["outstanding"]==hosts[2:]
            assert report["phases"][2]["failed"]==["lab1"]
            assert all(p["approver"]=="manager" and p["url"]=="/runs/"+p["runId"] for p in report["phases"][:3])
            print("PASS approved revision, validation evidence and distinct host counts",flush=True)
            assert all(not st.get("runId") for st in steps[3:])
            denied(lambda: api(gate, dict(previous=rid)), 409)
        finally:
            dc("exec", "-T", "runner", "sh", "-ec", 'ln -s "$(command -v python3)" /tmp/lab-python')
        rid, route = request(1)
        assert "Timeout" in wait(rid, "failed")
        assert not expect_plan("failed")[1].get("runId")
        print("PASS service checks, two changes, one failed post-check, no continuation and closed port", flush=True)

    service_checks()
    pilot = api(stages, body)
    assert pilot["status"] == "awaiting"
    plan = "workflow-runs/"+pilot["id"]
    first = "runs/"+pilot["runId"]
    denied(lambda: api(first+"/approve", {}), 403)
    other(first+"/approve", {})
    wait(pilot["runId"], "success")

    def paused(index):
        for _ in range(30):
            wr = api(plan)
            if wr["status"] == "paused":
                assert wr["steps"][index]["batch"]["completed"] == body["batches"][index]
                assert all(not s.get("runId") for s in wr["steps"][index+1:])
                return
            time.sleep(.5)
        raise AssertionError(wr)

    paused(0)
    dc("restart", "api")
    start()
    paused(0)
    gate = plan+"/continue"
    denied(lambda: other(gate, dict(previous=pilot["runId"])), 403)
    second = api(gate, dict(previous=pilot["runId"]))
    assert second["status"] == "queued", second
    wait(second["runId"], "success")
    paused(1)
    dc("exec","-T","db","psql","-U","ansible","-d","ansible_ui","-v","ON_ERROR_STOP=1","-c",
       "UPDATE runs SET launch_source=jsonb_set(launch_source,'{approval,expires}',to_jsonb(now()-interval '1 minute')) WHERE id='"+second["runId"]+"'")
    last = api(gate, dict(previous=second["runId"]))
    assert last["status"] == "awaiting"
    other("runs/"+last["runId"]+"/approve", {})
    wait(last["runId"], "success")
    assert not api("projects/"+pid+"/workflows")
    body["requestId"] = api(stages,{})["requestId"]
    changed = api(stages, body)
    api("inventories/"+ten, dict(name="Changed",type="file",content="lab.ini"), "PUT")
    denied(lambda: other("runs/"+changed["runId"]+"/approve", {}), 409)
    print("PASS template-only staged launch, ten aliases, pilot, restart, approval reuse, renewal and drift")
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
