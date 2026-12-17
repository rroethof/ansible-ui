# Ansible UI roadmap

Work starts on `develop`. Stable releases reach `master` through release pull requests.
Follow [milestones](https://github.com/rroethof/ansible-ui/milestones) for progress and the [changelog](../CHANGELOG.md) for shipped changes.
Versions describe the intended order. No release dates are committed.

## [v0.5.0 · Accounts and administration](https://github.com/rroethof/ansible-ui/milestone/1)

- [#41 Separate My account from Administration](https://github.com/rroethof/ansible-ui/issues/41)
- [#42 Build a searchable user directory and account details](https://github.com/rroethof/ansible-ui/issues/42)
- [#43 Manage local and directory accounts safely](https://github.com/rroethof/ansible-ui/issues/43)
- [#44 List trusted browsers and revoke individual sessions](https://github.com/rroethof/ansible-ui/issues/44)

## [v0.5.1 · Security and audit](https://github.com/rroethof/ansible-ui/milestone/2)

- [#45 Add a security overview and account safeguards](https://github.com/rroethof/ansible-ui/issues/45)
- [#46 Standardize audit events and filters](https://github.com/rroethof/ansible-ui/issues/46)

## [v0.6.0 · Monitoring and logging](https://github.com/rroethof/ansible-ui/milestone/3)

- [#47 Extend Prometheus metrics and readiness checks](https://github.com/rroethof/ansible-ui/issues/47)
- [#48 Ship an importable Zabbix by HTTP template](https://github.com/rroethof/ansible-ui/issues/48)
- [#49 Provide Wazuh rules and structured syslog delivery](https://github.com/rroethof/ansible-ui/issues/49)
- [#50 Create Monitoring and Logging settings](https://github.com/rroethof/ansible-ui/issues/50)

## [v0.6.1 · Dashboards and diagnostics](https://github.com/rroethof/ansible-ui/milestone/4)

- [#51 Publish Grafana dashboards and monitoring diagnostics](https://github.com/rroethof/ansible-ui/issues/51)

## [v0.7.0 · Project access and LDAP](https://github.com/rroethof/ansible-ui/milestone/5)

- [#52 Introduce explicit project visibility and effective permissions](https://github.com/rroethof/ansible-ui/issues/52)
- [#53 Map LDAP groups to project roles](https://github.com/rroethof/ansible-ui/issues/53)

## [v0.8.0 · Automation identities](https://github.com/rroethof/ansible-ui/milestone/6)

- [#54 Add service accounts and scoped API tokens](https://github.com/rroethof/ansible-ui/issues/54)

## [v0.9.0 · Maintenance and recovery](https://github.com/rroethof/ansible-ui/milestone/7)

- [#55 Document and test backups, recovery and maintenance mode](https://github.com/rroethof/ansible-ui/issues/55)
- [#56 Make failed runs easier to investigate](https://github.com/rroethof/ansible-ui/issues/56)

## [v1.0.0 · Stable release](https://github.com/rroethof/ansible-ui/milestone/8)

- [#57 Verify stable installation, upgrade and distribution](https://github.com/rroethof/ansible-ui/issues/57)

See the [stable installation and release checklist](RELEASE.md) for reproducible tests and provenance notes.

## Release checks

- Run Go tests, build the frontend and review security checks on each pull request.
- Exercise first sign-in and the demo playbook on a clean installation.
- Verify streaming, persisted output and the recap after restart.
- For upgrades, check existing permissions and restore a backup before rollout.
