"""Exercise the actual queue with disposable localhost data."""
import datetime
import time
import urllib.error


def verify(api, wait, pid):
    path = f"projects/{pid}/calendar"
    initial = api(path)
    assert initial["manage"] and not initial["policy"]["enforce"]
    now = datetime.datetime.now(datetime.timezone.utc)
    def stamp(seconds):
        return (now + datetime.timedelta(seconds=seconds)).isoformat()

    policy = dict(zone="Europe/Amsterdam", enforce=True, excluded=[], windows=[
        dict(name="Pilot", hosts=["web01"], start=stamp(-60), end=stamp(6)),
        dict(name="Upgrade", hosts=["web01"], start=stamp(-30), end=stamp(6))])
    api("settings/maintenance", {"paused": True}, "PUT")
    try:
        api(path, policy, "PUT")
        items = api(path)["items"]
        assert len(items) == 2 and all(row["conflict"] for row in items)
        run = api("runs", {"projectId": pid, "playbook": "first.yml"})["id"]
        time.sleep(7)
        assert api("runs/"+run)["run"]["status"] == "queued"
    finally:
        api("settings/maintenance", {"paused": False}, "PUT")
    assert "maintenance window closed" in wait(run, "failed").lower()
    try:
        api("runs", {"projectId": pid, "playbook": "first.yml"})
    except urllib.error.HTTPError as error:
        assert error.code == 409, error.code
    else:
        raise AssertionError("closed window allowed a new run")
    api(path, initial["policy"], "PUT")
    print("PASS calendar conflicts, expired queue and blocked launch")
