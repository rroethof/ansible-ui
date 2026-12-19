"""Disposable aliases only. Unreachable is simulated with a loopback port."""
import datetime
import time
import urllib.error


def verify(api, pid, dc, start):
    def write(path, content):
        api("projects/"+pid+"/file", dict(path=path, content=content), "PUT")

    def denied(call):
        try:
            call()
        except urllib.error.HTTPError as error:
            assert error.code == 409, error.code
            return
        raise AssertionError("Unexpected launch")

    def await_state(job, state):
        for _ in range(80):
            run = api("workflow-runs/"+job["id"])
            if run["status"] == state:
                return run
            if run["status"] != "running":
                raise AssertionError(run)
            time.sleep(.5)
        raise AssertionError(run)

    inventory = "".join(f"{h} ansible_connection=local\n" for h in "abcd")
    write("batch.ini", inventory)
    write("batch.yml", "- hosts: all\n  gather_facts: false\n  tasks:\n    - ping:\n")
    inv = api("projects/"+pid+"/inventories", dict(name="Stages", content="batch.ini", type="file"))["id"]
    tpl = api("templates", dict(name="Stage", projectId=pid, inventoryId=inv, playbook="batch.yml"))
    wf = api("projects/"+pid+"/workflows", dict(name="Pilot", steps=[dict(templateId=tpl["id"], name="Check")]))
    path = "workflows/"+wf["id"]+"/stages"
    def plan():
        preview = api(path, {})
        assert preview.pop("hosts") == list("abcd")
        return dict(requestId=preview["requestId"], fingerprint=preview["fingerprint"],
                    batches=[["a","b"], ["c"], ["d"]],
                    deadline=(datetime.datetime.now(datetime.timezone.utc)+datetime.timedelta(minutes=10)).isoformat())

    body = plan()
    denied(lambda: api(path, dict(body, batches=[["a","b"],["a","c","d"]])))
    denied(lambda: api(path, dict(body, deadline="2001-01-01T00:00:00Z")))
    pilot = api(path, body)
    denied(lambda: api(path, body))
    first = await_state(pilot, "paused")
    assert first["steps"][0]["batch"]["completed"] == ["a","b"]
    dc("restart","api")
    start()
    assert await_state(pilot, "paused")["steps"] == first["steps"]
    gate = "workflow-runs/"+pilot["id"]+"/continue"
    previous = dict(previous=pilot["runId"])
    write("batch.ini", inventory+"e ansible_connection=local\n")
    denied(lambda: api(gate, previous))
    write("batch.ini", inventory)
    second = api(gate, previous)
    await_state(second, "paused")
    denied(lambda: api(gate, previous))
    third = api(gate, dict(previous=second["runId"]))
    result = await_state(third, "success")
    assert [h for st in result["steps"] for h in st["batch"]["completed"]] == list("abcd")
    write("batch.ini", inventory.replace("b ansible_connection=local", "b ansible_connection=ssh ansible_host=127.0.0.1 ansible_port=1"))
    stopped = api(path, plan())
    failed = await_state(stopped, "failed")
    assert failed["steps"][0]["batch"]["failed"] == ["b"], failed
    assert all(not st.get("runId") for st in failed["steps"][1:])
    denied(lambda: api("workflow-runs/"+stopped["id"]+"/continue", dict(previous=stopped["runId"])))
    print("PASS pilot, restart, duplicate gates, changed inventory, deadline and unreachable host")
