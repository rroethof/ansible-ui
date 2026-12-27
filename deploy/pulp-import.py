"""Executed by pulpcore-manager shell. Publish only a complete bootstrap set."""
from django.core.files.base import ContentFile
from django.db import transaction
from django_guid import set_guid
from pulp_ansible.app.models import AnsibleRepository, CollectionVersion
from pulp_ansible.app.tasks.collections import import_collection
from pulpcore.plugin.models import PulpTemporaryFile, Task
from pulpcore.plugin.tasking import dispatch
from uuid import uuid4
import hashlib
import io
import json
import sys
import tarfile
import time

set_guid(uuid4().hex)
repo = AnsibleRepository.objects.get(name="community")
if repo.latest_version().content.exists():
    raise SystemExit("Refusing to seed a nonempty mirror")
staging, _ = AnsibleRepository.objects.get_or_create(name="aui-bootstrap")
ids = []
with tarfile.open(fileobj=io.BytesIO(sys.stdin.buffer.read())) as archive:
    for item in json.load(archive.extractfile("index.json")):
        ns, name, version, digest, filename = item
        data = archive.extractfile(filename).read()
        if hashlib.sha256(data).hexdigest() != digest:
            raise ValueError("Invalid collection transfer")
        query = CollectionVersion.objects.filter(namespace=ns, name=name, version=version)
        if not query.filter(pk__in=staging.latest_version().content).exists():
            upload = PulpTemporaryFile(file=ContentFile(data, name=filename))
            upload.save()
            task = dispatch(import_collection, exclusive_resources=[staging], kwargs={
                "temp_file_pk": str(upload.pk), "repository_pk": str(staging.pk),
                "expected_namespace": ns, "expected_name": name, "expected_version": version,
            })
            for _ in range(300):
                time.sleep(1)
                task.refresh_from_db()
                if task.state == "completed":
                    break
                if task.state not in ("waiting", "running"):
                    raise RuntimeError(f"Check Pulp import task {task.pk}")
            else:
                raise TimeoutError(str(task.pk))
        obj = query.get(pk__in=staging.latest_version().content)
        ids.append(obj.pk)
        print(f"Staged {ns}.{name} {version}", flush=True)

with transaction.atomic():
    repo = AnsibleRepository.objects.select_for_update().get(pk=repo.pk)
    if repo.latest_version().content.exists():
        raise RuntimeError("Mirror changed during staging")
    with repo.new_version() as new:
        new.add_content(CollectionVersion.objects.filter(pk__in=ids))
    if repo.latest_version().content.count() != len(ids):
        raise RuntimeError("Incomplete publication")
print("Published", len(ids))
