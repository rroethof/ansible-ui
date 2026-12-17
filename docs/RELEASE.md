# Stable release verification

Use a clean Linux host with Docker Compose v2 and the exact Git tag. Keep the
previous API and runner images available locally for the restore test. Record
the Git commit, image IDs, platform, date and test results for each deployment.
The release workflow publishes a tag and changelog notes. Images are built
locally. Tags on external base images can change between builds.

## Installation and first run

1. Build with `TAG=v1.0.0 bash deploy/build.sh`. Use the stock Compose file with
   unique APP_SECRET and POSTGRES_PASSWORD values, `SEED_DEMO=false` and a
   loopback binding. Set `COOKIE_SECURE=true` behind HTTPS. At the TLS proxy,
   forward Host, X-Forwarded-Proto, Upgrade and Connection over HTTP/1.1.
2. Open the HTTPS origin, register the first administrator and verify a second
   factor. The project list should be empty. Create a local project with
   `inventory.ini` containing `localhost ansible_connection=local`.
3. Save the following as `first.yml` and select it in **New run**. Check the
   live message before completion, then reopen the log and verify one host.

```yaml
- hosts: localhost
  gather_facts: false
  tasks:
    - ansible.builtin.debug:
        msg: live-stream-confirmed
    - ansible.builtin.pause:
        seconds: 4
```

## Reproducible checks

Run on a disposable Linux Docker host with loopback access. Both drills create
random Compose projects and remove their own volumes. They require Python 3,
OpenSSL, PostgreSQL 16 Alpine and the application images.

```sh
docker pull postgres:16-alpine
docker pull nginx:alpine
python3 -m venv /tmp/aui-stable-env
/tmp/aui-stable-env/bin/pip install websockets==15.0.1
/tmp/aui-stable-env/bin/python deploy/stable-test.py v1.0.0
python3 deploy/recovery-test.py v0.9.0 v1.0.0
git rev-parse HEAD
docker image inspect --format '{{.Os}}/{{.Architecture}} {{.Id}}' ansible-ui/api:v1.0.0 ansible-ui/runner:v1.0.0
```

The first test uses an ephemeral TLS certificate trusted by the test client,
a real nginx proxy and authenticated WebSocket streaming. It checks dispatch
pause and resume via the admin API. The second test exercises [recovery](RECOVERY.md)
including rollback with the original database, project files and application
secret. Keep production credentials and data out of both tests.

## Source and assets

- [License scope](../LICENSE) applies to source and local builds. The
  [upstream README](https://github.com/beztebya666/ansible-ui/blob/81d804cfb25a6080d4d339e69c41eb5f21f25bbf/README.md#license)
  names MIT. The notice and terms for the exact inherited snapshot remain
  unverified. Keep the original material and attribution under review before
  redistribution. The GPL grant covers Ronny Roethof’s original contributions.
- The initial import `806c83b` includes the documentation screenshots. The
  pixel mark and fox art entered in `284de93` and `1e05f36`. Commit history
  establishes when assets entered this repository. It does not establish
  permission to redistribute third-party marks or screenshots.
- JetBrains Mono Regular and SemiBold in `web/src/assets/fonts` matched the
  [upstream webfonts](https://github.com/JetBrains/JetBrainsMono/tree/master/fonts/webfonts)
  by SHA-256 during review. The [OFL notice](../web/public/licenses/JetBrainsMono-OFL.txt)
  ships at `/licenses/JetBrainsMono-OFL.txt`.
- API and runner images include the project license scope and GPL text under
  `/usr/share/doc/ansible-ui/`. Review dependencies, base images, external
  tools and their licenses separately before publishing binaries. This
  checklist does not certify third-party distribution rights.
