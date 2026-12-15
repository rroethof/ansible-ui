# Working on Ansible UI

## Go API and storage

- Check project membership and permissions in the API for each resource.
  Test a permitted request and a request from a different project.
- Pass request contexts to database calls. Use a transaction when a change
  must update several records together.
- When changing a response, update the Go model, TypeScript types and
  [API reference](docs/API.md) together. Check how older records are displayed.

## React and TypeScript

- Reuse the API client in `web/src/lib/api.ts` and the existing preference
  helpers for labels, dates and time zones.
- Show loading, empty and error states separately. A failed request should
  not look like an empty inventory.
- Close subscriptions when leaving a run. Test switching between two runs
  while output is streaming and check that their logs stay separate.

## Ansible and the runner

- Pass command arguments separately. Keep credentials out of command lines,
  terminal output, error messages and saved artifacts.
- Use an explicit inventory and limit for test runs. Check which hosts match
  before running a playbook that changes state.
- Keep bundled examples local to the runner. Use sample credentials and
  temporary paths. Run examples twice to check that repeat runs behave as intended.
- Test cancellation as well as normal completion. Confirm the process exits
  and the UI shows the final state after a reload.

## Operating Ansible UI

- Create the administrator account before allowing other users to connect.
  Expose the web endpoint through HTTPS and forward WebSocket upgrades.
  Keep PostgreSQL and the runner on the private network.
- Treat permission to edit executable project files as permission to run
  code with the runner’s access. Scope credentials and network access accordingly.
- Keep `APP_SECRET` outside the checkout. Preserve it across upgrades and
  store a recovery copy separately from database backups.
- Back up PostgreSQL and the shared data volume before upgrades. Test recovery
  on a separate installation before relying on the backup.

See [Contributing](CONTRIBUTING.md) for the build and test commands.
