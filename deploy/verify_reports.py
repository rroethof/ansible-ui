"""Report acceptance test for the disposable stable-test stack only."""
import datetime
import json
import time
import urllib.error


def verify(api, pid, dc, client, base, wait):
    def sql(q):
        return dc("exec", "-T", "db", "psql", "-U", "ansible", "-d", "ansible_ui",
                  "-At", "-v", "ON_ERROR_STOP=1", "-c", q).decode().strip()

    hosts = [f"node{i}" for i in range(10)]
    marker = "synthetic-private-log-value"
    for path, content in (
        ("report.ini", "".join(h+" ansible_connection=local\n" for h in hosts)),
        ("report.yml", "- hosts: all\n  gather_facts: false\n  tasks:\n"
         "    - debug: msg="+marker+"\n    - fail: msg=controlled\n      when: inventory_hostname == 'node1'\n"),
    ):
        api("projects/"+pid+"/file", dict(path=path, content=content), "PUT")
    inv = api("projects/"+pid+"/inventories", dict(name="Report", content="report.ini", type="file"))["id"]
    task = api("templates", dict(name="Pilot report", projectId=pid, inventoryId=inv, playbook="report.yml"))
    route = "templates/"+task["id"]+"/stages"
    preview = api(route, {})
    deadline = datetime.datetime.now(datetime.timezone.utc)+datetime.timedelta(minutes=15)
    job = api(route, dict(requestId=preview["requestId"], fingerprint=preview["fingerprint"],
                          reference="CHG-1150", batches=[hosts[:2],hosts[2:]], deadline=deadline.isoformat()))
    rid, plan = job["runId"], job["id"]
    assert marker in wait(rid, "failed")
    for _ in range(40):
        if api("workflow-runs/"+plan)["status"] == "failed":
            break
        time.sleep(.25)
    url = base+"workflow-runs/"+plan+"/report?format="

    def export(fmt):
        with client.open(url+fmt, timeout=15) as response:
            assert "no-store" in response.headers["Cache-Control"]
            raw = response.read().decode()
            assert marker not in raw and "CHG-1150" in raw and rid in raw
            return raw

    data = json.loads(export("json"))
    assert data["schemaVersion"] == 1 and data["requester"] == "admin"
    assert data["reviewedHosts"] == hosts
    assert data["summary"] == dict(completed=["node0"], failed=["node1"], skipped=[], outstanding=hosts[2:]), data
    page = export("print")
    for n, label in [(1,"completed"), (1,"failed"), (0,"skipped"), (8,"outstanding")]:
        assert f"<b>{n}</b> {label}" in page
    assert all(h in page for h in hosts)
    assert sql(f"select count(*) from activity where action='change.export' and target='{plan}' and project_id='{pid}'") == "2"
    print("PASS both change reports, 1 completed, 1 failed, 8 outstanding, no raw output and audited exports", flush=True)
    sql(f"delete from runs where id='{rid}'")
    assert "no longer available" in export("print")
    retained = json.loads(export("json"))
    assert retained["summary"] == data["summary"] and retained["phases"][0]["gap"]
    sql(f"update projects set visibility='private' where id='{pid}'; delete from project_members where project_id='{pid}'; update users set role='user' where username='admin'")
    try:
        for fmt in ("json","print"):
            try:
                export(fmt)
            except urllib.error.HTTPError as error:
                assert error.code in (403,404), error.code
            else:
                raise AssertionError("export after access revocation")
    finally:
        sql("update users set role='admin' where username='admin'")
    print("PASS retention gap and revoked project access", flush=True)
