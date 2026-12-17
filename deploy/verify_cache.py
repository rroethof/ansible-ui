"""Optional Galaxy integration checks for the disposable stable-test stack."""
import time


def verify(api, wait, pid, dc):
    def write(path,content):
        api("projects/"+pid+"/file",{"path":path,"content":content},"PUT")
    write("cache.yml","- hosts: localhost\n  gather_facts: false\n  tasks:\n    - debug: msg=cache-test\n")
    def check(label,version,expected,refresh=False):
        write("requirements.yml","collections:\n  - name: ansible.posix\n    version: "+version+"\n")
        body=dict(projectId=pid,playbook="cache.yml")
        if refresh:
            p=api("runs/review",dict(body,review={}))
            body["review"]=dict(refreshGalaxy=True,confirm=p["fingerprint"],acceptUnknown=True)
        started=time.monotonic()
        rid=api("runs",body)["id"]
        output=wait(rid,"failed" if label=="broken" else "success")
        print(label, round(time.monotonic()-started,2),output.count("Downloading "),[s for s in output.splitlines() if "Galaxy " in s])
        assert expected in output, output[-1000:]
        if label=="broken":
            assert "Playbook started" not in output
        else:
            assert output.count("Downloading ") == (0 if label=="warm" else 1)
    check("cold","2.1.0","cache stored")
    check("warm","2.1.0","cache hit")
    dc("up","-d","--no-deps","--force-recreate","--wait","runner")
    check("replacement","2.1.0","cache stored")
    check("changed","2.0.0","cache miss")
    check("refresh","2.1.0","cache miss",True)
    check("broken","999.999.999","Preparation failed")
    print("PASS cache")
