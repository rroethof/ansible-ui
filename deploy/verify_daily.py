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
""")
    ids=[]
    for inv in ["East","West"]:
        write(inv+".ini","shared ansible_connection=local\n")
        ids.append(inventory(inv,inv+".ini"))
    tid=api("templates",dict(name="Daily run",projectId=pid,playbook="daily.yml",inventoryId=ids[0],inventoryIds=ids,prompts=dict(inventory=True,limit=True)))["id"]
    executions=[]
    for inv in ids:
        job=api("templates/"+tid+"/run",dict(inventoryId=inv,limit="shared"))["id"]
        wait(job,"failed")
        executions.append(job)
    hist=api("daily/hosts?host=shared")
    assert len(hist["items"])==2 and {h["inventoryId"] for h in hist["items"]}==set(ids),hist
    assert all(h["failure"]["number"]==2 for h in hist["items"]),hist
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
