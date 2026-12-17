"""Optional incident lifecycle checks for the disposable stable-test project."""


def verify(api, wait, pid):
    def write(path,content):
        api("projects/"+pid+"/file",{"path":path,"content":content},"PUT")
    def inventory(name,path,kind="file"):
        return api("projects/"+pid+"/inventories",dict(name=name,content=path,type=kind))["id"]
    good="- hosts: all\n  gather_facts: false\n  tasks:\n    - debug: msg=private-marker\n"
    def launch(ok,limit=""):
        write("ops.yml",good if ok else good.replace("debug:","fail:"))
        run=api("templates/"+tid+"/run",dict(inventoryId=inv,limit=limit))["id"]
        wait(run,"success" if ok else "failed")
        return run
    write("ops.yml",good)
    write("lab.ini","alpha ansible_connection=local\nbeta ansible_connection=local\n")
    inv=inventory("Lab","lab.ini")
    tid=api("templates",dict(name="Inbox test",projectId=pid,playbook="ops.yml",inventoryId=inv,inventoryIds=[inv],prompts=dict(inventory=True,limit=True)))["id"]
    before=launch(True)
    fails=[launch(False) for _ in range(3)]
    def inbox(closed=False):
        result=[x for x in api("incidents?closed="+str(closed).lower())["items"] if x["name"]=="Inbox test"]
        assert "private-marker" not in str(result)
        return result
    i,=inbox()
    assert i["count"]==3 and i["previous"]==before and i["runs"]==fails[::-1], i
    api("incidents/"+i["id"], dict(projectId=pid, action="acknowledge", revision=i["revision"],
                                  owner="admin", note="investigating"), "PUT")
    assert inbox()[0]["owner"]=="admin"
    launch(True,"alpha")
    assert inbox()[0]["state"]=="acknowledged"
    after=launch(True)
    assert not inbox() and inbox(True)[0]["recovery"]==after
    print("PASS incidents, full and partial recovery, assignment",flush=True)
    launch(False)
    i,=inbox()
    api("incidents/"+i["id"], dict(projectId=pid, action="resolve", revision=i["revision"],
                                  note="Manual review complete"), "PUT")
    assert not inbox() and len(inbox(True)) == 2
    print("PASS incident resolution")
