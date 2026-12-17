"""Two disposable runners and a local Git fixture. Never points at a real inventory."""
import json
import time
import urllib.request


def configure(proxy, source):
    cfg = json.loads(proxy.read_text())
    cfg["services"]["second"] = {
        "image": "ansible-ui/runner:" + source,
        "depends_on": ["api"],
        "environment": {"API_URL": "http://api:8080", "RUNNER_NAME": "test.second",
                        "RUNNER_ADVERTISE_URL": "ws://second:8081",
                        "RUNNER_TAGS": "default,isolated", "DATA_DIR": "/data"},
    }
    proxy.write_text(json.dumps(cfg))


def verify(api, dc, wait, client, base, token):
    api("settings/monitoring", dict(mode="stdout", groups=["settings"], zabbix=True), "PUT")
    def scrape(path):
        req = urllib.request.Request(base.removesuffix("api/") + path,
                                     headers={"Authorization": "Bearer " + token})
        with client.open(req, timeout=5) as res:
            return res.read().decode()

    for _ in range(40):
        agents = api("runners")
        if len(agents) == 2 and all(r["health"]["ansible"] for r in agents):
            break
        time.sleep(1)
    assert len(agents) == 2 and all(r["health"]["freeBytes"] > 0 for r in agents), agents
    primary, second = agents
    assert primary["builtin"]
    dc("exec", "-T", "runner", "sh", "-ec", """
            git init -q -b main /tmp/fixture
            cd /tmp/fixture
            echo 'localhost ansible_connection=local' > lab.ini
            printf '%s\\n' '- hosts: localhost' '  gather_facts: false' '  tasks:' '    - pause: seconds=5' > check.yml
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
              dict(name="Lab", content="lab.ini", type="file", runnerTag="isolated"))["id"]
    def launch(**kw):
        return api("runs", dict(projectId=pid, playbook="check.yml", **kw))["id"]

    def get(job):
        return api("runs/" + job)["run"]

    def drain(value):
        api("runners/" + second["id"] + "/drain", {"draining": value}, "PUT")

    active = launch(inventoryId=inv)
    for _ in range(100):
        if get(active)["status"] == "running":
            break
        time.sleep(.1)
    assert get(active)["status"] == "running"
    drain(True)
    pinned = launch(inventoryId=inv, runnerTag="default")
    movable = launch()
    time.sleep(1)
    assert "draining" in get(pinned)["queueReason"]
    metrics = scrape("metrics")
    assert "test.second" not in metrics
    assert 'ansibleui_runner_draining{runner_id="' + second["id"] + '"} 1' in metrics
    snapshot = json.loads(scrape("metrics/zabbix"))
    assert snapshot["queueAge"] > 0 and snapshot["runners"][1]["draining"] == 1
    wait(active, "success")
    wait(movable, "success")
    assert get(active)["runnerId"] == second["id"]
    assert get(movable)["runnerId"] == primary["id"]
    assert get(pinned)["status"] == "queued"
    drain(False)
    wait(pinned, "success")
    assert get(pinned)["runnerId"] == second["id"]
    snapshot = json.loads(scrape("metrics/zabbix"))
    assert snapshot["queueAge"] == 0 and snapshot["runners"][1]["draining"] == 0
    assert "ansibleui_runner_cache_total" in metrics
    logs = dc("logs", "--no-color", "api")
    assert b'"event":"runner.drained"' in logs and b'"event":"runner.resumed"' in logs
    print("PASS two-runner drain, affinity, active job, fallback, queue and recovery")
