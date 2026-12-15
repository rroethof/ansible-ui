# Ansible UI roadmap

These milestones describe planned work. Completed changes belong in the
[changelog](../CHANGELOG.md).

## 0.1.0 — Run a playbook from a fresh checkout

- [ ] Build the API and runner on a clean Linux host using the documented commands.
- [ ] Create the first administrator and launch Hello World from the demo project.
- [ ] Verify that the terminal streams output and that the recap survives a restart.
- [ ] Run Go tests and the frontend build in CI on each pull request.
- [ ] Review the provenance of inherited code and assets. Resolve distribution rights before publishing source or images.

## 0.2.0 — Operate a persistent installation

- [ ] Provide a deployment example with HTTPS, WebSocket forwarding and demo data disabled.
- [ ] Document how to back up PostgreSQL, project files and the application key.
- [ ] Restore a backup into a separate installation and verify a run with a test credential.

## 0.3.0 — Make failed runs easier to investigate

- [ ] Show the project revision and inventory used for a run alongside its result.
- [ ] Make it possible to jump from a failed host in the recap to its task output.
- [ ] Test these steps with failed, unreachable and skipped hosts.
