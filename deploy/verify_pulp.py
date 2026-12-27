"""Exercise the actual Ansible CLI against a disposable TLS Galaxy v3 fixture."""
import base64
import hashlib
import json
import secrets
import subprocess

password = secrets.token_hex(18)


def configure(root, proxy, tag):
    archive = root / "fixture.tar.gz"
    command = """cd /tmp
ansible-galaxy collection init demo.tools >/dev/null
cd demo/tools
ansible-galaxy collection build >/dev/null
cat demo-tools-1.0.0.tar.gz"""
    archive.write_bytes(subprocess.check_output([
        "docker", "run", "--rm", "--network", "none", "--entrypoint", "sh",
        "ansible-ui/runner:"+tag, "-ec", command]))
    archive.chmod(0o644)
    path = "/pulp_ansible/galaxy/demo/"
    api = path + "api/"
    index = api + "v3/collections/"
    collection = index + "demo/tools/"
    versions = collection + "versions/"
    version = versions + "1.0.0/"
    routes = {
        api: dict(available_versions=dict(v3="v3/")),
        index: dict(meta=dict(count=1),data=[dict(namespace="demo",name="tools",highest_version=dict(version="1.0.0"))]),
        collection: dict(created_at="2026-01-01T00:00:00Z",updated_at="2026-01-01T00:00:00Z"),
        versions: dict(data=[dict(version="1.0.0")],links=dict(next=None)),
        version: dict(namespace=dict(name="demo"),collection=dict(name="tools"),version="1.0.0",
                      href=version,download_url="https://proxy/fixture.tar.gz",
                      metadata=dict(dependencies={}),artifact=dict(sha256=hashlib.sha256(archive.read_bytes()).hexdigest())),
    }
    auth = base64.b64encode(("reader:"+password).encode()).decode()
    extra = 'location = /fixture.tar.gz { alias /tmp/fixture.tar.gz; }\n'
    extra += 'location = '+path+' { return 404; }\n'
    for k,v in routes.items():
        extra += 'location = '+k+' { if ($http_authorization != "Basic '+auth+'") { return 401; } default_type application/json; return 200 \''+json.dumps(v)+'\'; }\n'
    extra += 'location = '+path.rstrip("/")+' { return 404; }\n'
    for k in routes:
        extra += 'location = '+k.rstrip("/")+' { rewrite ^ '+k+' last; }\n'
    conf = root / "default.conf"
    conf.write_text(conf.read_text().replace("location / {", extra+"location / {"))
    servers = root / "servers.json"
    servers.write_text(json.dumps({"local":dict(url="https://proxy"+path,username="reader",password=password),
                                   "wrong":dict(url="https://proxy"+path,username="reader",password="invalid")}))
    servers.chmod(0o644)
    cfg = json.loads(proxy.read_text())
    cfg["services"]["proxy"]["volumes"].append(str(archive)+":/tmp/fixture.tar.gz:ro")
    for name in ("runner","api"):
        cfg["services"][name] = dict(environment=dict(SSL_CERT_FILE="/tmp/test-root.crt"),
                                      volumes=[str(root/"localhost.crt")+":/tmp/test-root.crt:ro"])
    cfg["services"]["api"]["environment"]["GALAXY_SERVERS_FILE"]="/tmp/servers.json"
    cfg["services"]["api"]["volumes"].append(str(servers)+":/tmp/servers.json:ro")
    proxy.write_text(json.dumps(cfg))


def verify(api,wait,pid):
    cfg=api("settings/galaxy")
    assert len(cfg["servers"])==2 and password not in json.dumps(cfg)
    assert not api("settings/galaxy/test",dict(name="wrong"))["available"]
    report=api("settings/galaxy/test",dict(name="local"))
    assert report["available"] and report["count"]==1 and report["kind"]=="Pulp",report
    api("settings/galaxy",dict(policy=dict(mode="prefer-cache",server="wrong",sources={pid:"local"})),"PUT")
    api("projects/"+pid+"/file",dict(path="requirements.yml",content="collections:\n  - name: demo.tools\n    version: 1.0.0\n"),"PUT")
    for action in ("refresh","validate"):
        rid=api("settings/galaxy/tasks",dict(action=action,projectId=pid))["id"]
        try:
            output=wait(rid,"success")
        except AssertionError:
            print(api("runs/"+rid+"/log")["output"][-800:].replace(password,"***"))
            raise
        assert password not in output and "demo/tools" in output and "Playbook started" not in output
    print("PASS private TLS server, Basic authentication, invalid credentials, project override, install and local validation")
