"""Exercise inventory history with disposable YAML sources and local-only hosts."""
import urllib.error


def verify(api, wait, pid):
    def write(path, content):
        api("projects/" + pid + "/file", {"path": path, "content": content}, "PUT")

    def denied(path, data=None):
        try:
            api(path, data)
        except urllib.error.HTTPError as error:
            assert error.code in (400, 403, 404, 409), error.code
            assert b"secret-marker" not in error.read()
            return
        raise AssertionError("Unexpected success " + path)

    def update(group, hosts):
        rows = "".join("        " + host + ":\n          ansible_connection: local\n" for host in hosts)
        write("lab.yml", "all:\n  children:\n    " + group + ":\n      hosts:\n" + rows +
              "      vars:\n        private_value: secret-marker\n")

    update("web", ["alpha"])
    write("check.yml", "- hosts: all\n  gather_facts: false\n  tasks:\n    - debug: msg=checked\n")
    inv = api("projects/" + pid + "/inventories", dict(name="Lab", content="lab.yml", type="file"))["id"]
    path = "inventories/" + inv
    history = path + "/snapshots"
    hosts = path + "/hosts"
    assert api(hosts)["state"] == "complete", api(history)
    assert api(hosts)["hosts"] == ["alpha"]
    assert len(api(history)["versions"]) == 1
    body = dict(projectId=pid, inventoryId=inv, playbook="check.yml", limit="a*:b*:g*")
    def review():
        return api("runs/review", dict(body, review={}))
    def launch(preview, accept=False):
        return dict(body, review=dict(confirm=preview["fingerprint"], acceptUnknown=accept))
    first = review()
    assert first["hosts"] == ["alpha"], first
    rid = api("runs", launch(first))["id"]
    wait(rid, "success")
    update("db", ["alpha", "beta", "gamma"])
    assert api(hosts)["total"] == 3
    timeline=api("daily/hosts?host=alpha&inventoryId="+inv)
    assert timeline["items"][0]["id"]==rid,timeline
    events=timeline["membership"]
    assert len(events)==2 and "web" in events[1]["before"] and "db" in events[1]["groups"],events
    assert "secret-marker" not in str(events)
    versions = api(history)["versions"]
    assert len(versions) == 2, api(history)
    diff = api(history + "?from=" + versions[1]["id"] + "&to=" + versions[0]["id"])
    assert diff["added"] == ["beta", "gamma"] and not diff["removed"], diff
    assert diff["changed"] == [dict(name="alpha", before=["web"], after=["db"])]
    assert "secret-marker" not in str(diff)
    p = review()
    assert p["added"] == ["beta", "gamma"] and p["previousCount"] == 1, p
    denied("runs", launch(p))
    update("db", ["alpha", "beta"])
    denied("runs", launch(p, True))
    wait(api("runs", launch(review(), True))["id"], "success")
    write("lab.yml", "invalid: [secret-marker\n")
    denied(hosts)
    h = api(history)
    assert h["versions"] == versions and h["status"] == "failed", h
    print("PASS YAML history, group move, expansion, stale review and failed refresh")
    return inv
