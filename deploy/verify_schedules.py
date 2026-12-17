"""Exercise three due intervals without waiting for wall clock minutes.
Only invoked by stable-test.py against its disposable Compose database.
"""
import time


def verify(api, wait, pid, dc, start):
    import datetime,collections,urllib.parse
    def sql(q):
        return dc("exec","-T","db","psql","-U","ansible","-d","ansible_ui","-At","-v","ON_ERROR_STOP=1","-c",q).decode().strip()
    def after(minutes):
        return (datetime.datetime.now(datetime.timezone.utc)+datetime.timedelta(minutes=minutes)).isoformat()
    def checkqueue():
        return api("settings/maintenance/queue")
    assert len(api("schedules/preview?"+urllib.parse.urlencode(dict(cron="30 2 * * *",timezone="Europe/Amsterdam"))))==5
    api("settings/maintenance",dict(paused=True,reason="Migration test",until=after(30)),"PUT")
    assert api("maintenance/status")["reason"]=="Migration test"
    api("projects/"+pid+"/file",dict(path="quick.yml",content="- hosts: localhost\n  gather_facts: false\n  tasks:\n    - debug: msg=ok\n"),"PUT")
    tpl=dict(name="Scheduled",projectId=pid,playbook="quick.yml")
    tid=api("templates",tpl)["id"]
    hold=api("templates",dict(tpl,name="Approval",requiresApproval=True))["id"]
    api("templates/"+hold+"/run",{})
    manual=api("runs",dict(projectId=pid,playbook="quick.yml"))["id"]
    stale=api("runs",dict(projectId=pid,playbook="quick.yml"))["id"]
    for policy in ("queue","skip","latest"):
        api("schedules",dict(templateId=tid,name=policy,cron="0 0 1 1 *",timezone="Europe/Amsterdam",overlap=policy))
    api("schedules",dict(templateId=tid,name="once",once=True,runAt=after(30)))
    wid=api("projects/"+pid+"/workflows",dict(name="Workflow",steps=[dict(templateId=tid,name="one")]))["id"]
    api("schedules",dict(workflowId=wid,name="wf",cron="0 0 1 1 *",overlap="latest"))
    for i in range(3):
        sql("update schedules set next_run_at=now()-interval '1 second' where active")
        dc("restart","api")
        start()
        for attempt in range(50):
            if sql("select count(*) from schedules where active and next_run_at<now()")=="0":break
            time.sleep(.5)
        print("PASS interval",i+1,collections.Counter(j["schedule"] for j in checkqueue()),flush=True)
    dc("restart","api")
    start()
    jobs=checkqueue()
    assert collections.Counter(j['schedule'] for j in jobs)=={"queue":3,"skip":1,"latest":1,"once":1,"wf":1,"":3},jobs
    assert next(j for j in api("schedules") if j["name"]=="skip")["blockedBy"]==next(j for j in jobs if j["schedule"]=="skip")["id"]
    assert sql("select count(*) from runs where status='canceled'")=="4"
    assert api("maintenance/status")["reason"]=="Migration test"
    try: api("settings/maintenance/cancel",dict(id=stale,reason=" "))
    except urllib.error.HTTPError as ex: assert ex.code==400
    else: raise AssertionError("reason missing")
    api("settings/maintenance/cancel",dict(id=stale,reason="Window closed"))
    assert sql("select count(*) from activity where action='maintenance.canceled' and detail='Window closed'")=="1"
    print("PASS durable queue, skip blocker and audited cancel",flush=True)
    api("settings/maintenance",dict(paused=False),"PUT")
    assert not api("maintenance/status")["paused"]
    for j in jobs:
        if j["id"]!=stale and j["status"]=="queued":wait(j["id"],"success")
    assert len(checkqueue())==1 and checkqueue()[0]["status"]=="awaiting"
    print("PASS resume, manual, one-time and approvals")
