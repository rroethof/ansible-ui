# Working on Ansible UI

## Run the UI against your local stack

Start with the [local Docker setup](README.md#run-locally-from-source) if
you need an API, a runner and PostgreSQL. If you already have a test stack,
reuse it. Check the published API port with `docker ps`.

For React or TypeScript changes, start Vite from the repository root.
This example uses Node.js 26 and an API published on port 18080.

```bash
cd web
npm ci
VITE_API_TARGET=http://127.0.0.1:18080 npm run dev -- --host 127.0.0.1
```

Open [the development UI](http://127.0.0.1:5173). Vite proxies both
`/api` and `/ws`. Omit `VITE_API_TARGET` for the README setup on port 8080.
The UI on the API port still serves the bundle built into the image.

Go changes require a rebuild of the affected container. For the README
setup, reload the same local settings and run `make up` again. Keep your
test database and credentials separate from production.

## Check the behaviour you changed

Run commands below from the repository root.

### Inventory and Limit

Follow a host lookup from `web/src/components/LimitField.tsx` through
`web/src/lib/api.ts` and `internal/api/inventory_resolve.go` to the runner.

```bash
go test -v -count=1 ./internal/runner -run '^TestInventoryPreviewSkipsVaultVariables$'
```

Check for **PASS** on the individual test. Go skips it when
`ansible-inventory` is missing. The fixture contains two YAML hosts and
a separate encrypted variables file. Listing hosts should work without
unlocking that file. A play using those variables still needs Vault access.

For a browser check, configure two [inventories](docs/INVENTORIES.md)
with distinct hostnames. Open **New run**, leave **Project default**
selected and open **Hosts** with an empty **Limit**. Select a host from
the second inventory. Verify that the inventory follows the selection
and that **Limit** contains the alias. Cancel before launching.

### Live output and Ansible playbooks

```bash
ansible-playbook -i localhost, --syntax-check examples/project/playbooks/01-hello.yml
```

Use the path of the playbook you edited. For a live check, launch
**Hello World** in **Demo · Ansible Examples**. The greeting and recap
should be visible when the run finishes. Reload and compare the saved
output. For a regression involving Galaxy downloads, repeat with a test
project that has requirements and keep the run page open during installation.

### Go and frontend builds

Set `AUI_TEST_DATABASE_URL` to a disposable PostgreSQL database to run
the account lifecycle tests. They create and remove an isolated schema.
Run `go test -count=1 ./internal/store` to exercise concurrent admin updates.

Use Go 1.26 or newer on Linux. Run the checks for the layers you touched.
The web build runs TypeScript before Vite.

```bash
go test ./...
go vet ./...
(cd web && npm ci && npm run build)
```

## Prepare a commit

Branch from `develop` and target `develop` in your PR. Enable the hook once per clone. If you already use
a custom hooks directory, call `sh .github/check-docs.sh` from your
existing pre-commit hook instead.

```bash
git config --local core.hooksPath .githooks
```

Every commit must change both files. Explain how to use or verify the
change in [README.md](README.md) and record the result under
[Unreleased](CHANGELOG.md#unreleased). For example, document how to
choose an inventory in the README and describe the corrected Vault
preview behaviour in the changelog.

Stage the implementation and tests, then review the complete staged diff.

```bash
git add README.md CHANGELOG.md
git diff --cached --check
git diff --cached
git hook run pre-commit
```

The hook checks staged content. CI compares each commit with its first
parent, including merges. A later documentation commit cannot repair an
earlier omission. Amend the affected commit on your own branch before
submitting it. The check cannot judge whether the text is useful.

For a Dependabot PR, create a branch from `develop`,
apply the reviewed update with `git cherry-pick --no-commit <sha>`,
update both documents and commit once. Run the relevant build above.
Link the replacement PR to the original update.

In the PR, give the steps to reproduce the original issue, the expected
result and the checks you ran. Remove secrets and real hostnames from
logs. Use [private reporting](SECURITY.md) for security issues. Identify
the source and licence of imported code or assets. See [LICENSE](LICENSE).

## Publish a stable release

1. Branch from the tested `develop` commit, for example with
   `git switch -c release/v0.1.0 develop`. Use a branch in this repository.
2. Keep the Unreleased heading. Move the release notes below a new heading
   such as `## 0.1.0 - 2026-12-15` using the actual release date. Remove
   the corresponding planned section and update the README for this version.
3. Update `internal/version/version.go` and run `npm version X.Y.Z --no-git-tag-version`
   in `web/`. Run `go test ./internal/version` to verify the versions agree.
4. Commit the changes together, push the branch and open a PR against
   `master`. Wait for the release, documentation, build and security checks.
5. After merging, check **Publish GitHub Release** in Actions. It tags the
   merged commit and publishes only the new dated changelog section.
   If publication fails, check the tag target and rerun the failed job.
   Existing tags must match the commit. Existing releases are left intact.
6. Merge `master` back into `develop`. Production deployment remains separate.
