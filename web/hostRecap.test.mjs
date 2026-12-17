import test from "node:test";
import assert from "node:assert/strict";
import { hostRecap } from "./src/lib/hostRecap.ts";

test("saved console links failures, unreachable and skipped hosts to their tasks", () => {
  const lines = [
    "TASK [first] ***", "\x1b[31mfatal: [router]: UNREACHABLE! => {}\x1b[0m",
    "skipping: [local]", "TASK [second] ***", "failed: [web -> localhost] (item=x)",
    "ok: [web]", "PLAY RECAP ****", "ok: [fake]",
  ];
  const expected = [
    ["router", "unreachable", 0, 1], ["web", "failed", 3, 4], ["local", "skipped", 0, 2],
  ];
  const persisted = JSON.parse(JSON.stringify(lines));
  assert.deepEqual(hostRecap(persisted).map(h => [h.host,h.status,h.task,h.line]), expected);
  assert.deepEqual(hostRecap(["fatal: [host]: FAILED! => {}"])[0].status, "failed");
  assert.deepEqual(hostRecap(["syntax error"]), []);
});
