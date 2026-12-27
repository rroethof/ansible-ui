package runner

const verifyMetadata = `
import hashlib,json,sys,yaml
from pathlib import Path
from ansible.galaxy.dependency_resolution.versioning import meets_requirements
root=Path(sys.argv[1])
pins={}
cols={}
roles={}
def require(ok):
    if not ok: raise ValueError("unverified dependency")
def check(have,name,want):
    require(name in have)
    if want and want!="*" and have[name]!=want:
        require(meets_requirements(have[name],want))
def digest(path):
    require(path.resolve().is_relative_to(root))
    return hashlib.sha256(path.read_bytes()).hexdigest()
for m in root.glob("collections/ansible_collections/*/*/MANIFEST.json"):
    manifest=json.loads(m.read_bytes())
    info=manifest["collection_info"]
    name=info["namespace"]+"."+info["name"]
    require(name==m.parent.parent.name+"."+m.parent.name and info["version"])
    cols[name]=pins[str(m.relative_to(root))]=info["version"]
    index=m.parent/"FILES.json"
    require(digest(index)==manifest["file_manifest_file"]["chksum_sha256"])
    for f in json.loads(index.read_bytes())["files"]:
        if f["ftype"]=="file":
            require(digest(m.parent/f["name"])==f["chksum_sha256"])
for m in root.glob("roles/*/meta/.galaxy_install_info"):
    version=str(yaml.safe_load(m.read_bytes())["version"])
    require(version not in ("", "None", "main", "master"))
    roles[m.parent.parent.name]=pins[str(m.relative_to(root))]=version
for req in json.load(sys.stdin):
    for c in req.get("Collections") or []: check(cols,c["Name"],c["Version"])
    for r in req.get("Roles") or []: check(roles,r["Name"],r["Version"])
for m in root.glob("collections/ansible_collections/*/*/MANIFEST.json"):
    for n,v in json.loads(m.read_bytes())["collection_info"].get("dependencies",{}).items():
        check(cols,n,v)
for m in root.glob("roles/*/meta/main.y*ml"):
    for dep in (yaml.safe_load(m.read_bytes()) or {}).get("dependencies") or []:
        if isinstance(dep,str): check(roles,dep,None)
        else: check(roles,dep.get("role") or dep.get("name"),dep.get("version"))
print(json.dumps(pins))
`
