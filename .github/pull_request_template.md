<!-- Choose develop as the base for daily work. Reserve master for stable releases. -->
## What changes for users?

<!-- Describe the problem, the result and any related issue. -->

## Background and alternatives

<!-- Link the issue and explain any trade-offs or constraints that shaped the fix. -->

## How did you verify it?

<!-- List commands, observed results and untested cases. Redact logs and screenshots. -->

## Upgrade impact

<!-- Mention database, environment, runner or inventory changes and rollback steps if applicable. -->

## Checklist

- [ ] I read [CONTRIBUTING](https://github.com/rroethof/ansible-ui/blob/master/CONTRIBUTING.md) and the [Code of Conduct](https://github.com/rroethof/ansible-ui/blob/master/CODE_OF_CONDUCT.md).
- [ ] I updated affected documentation and examples.
- [ ] I added or ran relevant tests and explained any gaps above. For Ansible changes, include a safe test run or applicable Molecule results.
- [ ] I checked the target branch.
- [ ] Every commit updates README.md and CHANGELOG.md.
- [ ] I removed secrets and private infrastructure details from the PR.

## Stable releases only

<!-- Delete this section for PRs targeting develop. -->
- [ ] The source branch is release/vX.Y.Z and the target is master.
- [ ] The dated changelog entry matches the version and includes upgrade notes.
- [ ] I verified a fresh install and an upgrade from the previous release, where applicable.
