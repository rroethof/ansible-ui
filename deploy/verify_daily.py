"""Exercise daily operations on the disposable stable-test project."""
import json
import urllib.error


def verify(api, wait, pid, rid):
    def blocked(path, data):
        try: api(path,data)
        except urllib.error.HTTPError as error:
            assert error.code in (400,403,404,409),error.code
            return
        raise AssertionError(path)
    def write(path,content):
        api("projects/"+pid+"/file",{"path":path,"content":content},"PUT")
    def inventory(name,path,kind="file"):
        return api("projects/"+pid+"/inventories",dict(name=name,content=path,type=kind))["id"]
    write("daily.yml","""- hosts: all
  gather_facts: false
  tasks:
    - name: private-task-marker
      debug: msg=private-secret-marker
      changed_when: true
    - name: controlled failure
      fail: msg=private-secret-marker
      when: fail_test | bool
""")
    ids=[]
    for inv in ["East","West"]:
        write(inv+".ini","shared ansible_connection=local fail_test="+("yes" if inv=="East" else "no")+"\n")
        ids.append(inventory(inv,inv+".ini"))
    tid=api("templates",dict(name="Daily run",projectId=pid,playbook="daily.yml",inventoryId=ids[0],inventoryIds=ids,prompts=dict(inventory=True,limit=True)))["id"]
    executions=[]
    for inv in ids:
        job=api("templates/"+tid+"/run",dict(inventoryId=inv,limit="shared"))["id"]
        wait(job,"failed" if inv==ids[0] else "success")
        executions.append(job)
    for inv in ids:
        assert api("inventories/"+inv+"/hosts")["state"]=="complete"
    hist=api("daily/hosts?host=shared")
    assert {m["inventoryId"] for m in hist["membership"]}==set(ids),hist
    for i,inv in enumerate(ids):
        selected=api("daily/hosts?host=shared&projectId="+pid+"&inventoryId="+inv)
        assert [x["id"] for x in selected["items"]]==[executions[i]],selected
        assert {m["inventoryId"] for m in selected["membership"]}=={inv}
        if i==1:
            assert not selected["items"][0].get("incident") and selected["items"][0]["failed"]==0
            continue
        incident=selected["items"][0]["incident"]
        inbox=api("incidents?incident="+incident)
        assert [v["id"] for v in inbox["items"]]==[incident],inbox
        assert "private-" not in json.dumps(selected)
    print("PASS exact inventory filter, host membership and open incident links",flush=True)
    assert len(hist["items"])==2 and {h["inventoryId"] for h in hist["items"]}==set(ids),hist
    assert [h["failure"]["number"] for h in hist["items"] if h.get("failure")]==[2],hist
    url="runs/"+executions[0]+"/comparison"
    assert api(url)[0]["id"]==executions[1]
    result=api(url+"?other="+executions[1])
    assert "private-" not in json.dumps(result) and all(j["changes"][0]["number"]==1 for j in result),result
    blocked(url+"?other="+rid,None)
    print("PASS separate histories, changed tasks, protected comparison",flush=True)
    api("daily/templates/"+tid, {"pinned": True}, "PUT")
    assert api("daily/templates")[0]["pinned"]
    api("daily/templates/"+tid, {"pinned": False}, "PUT")
    assert not api("daily/templates")[0]["pinned"]
