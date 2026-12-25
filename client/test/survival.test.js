import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { survivalEvidence, outcomeFor } from "../import.js";

const NOW = Date.now(), DAY = 86400000;
function repo() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "ondorio-surv-"));
  const g = (...a) => execFileSync("git", ["-C", dir, ...a], { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"] }).trim();
  g("init", "-q", "-b", "main"); g("config", "user.email", "me@example.test"); g("config", "user.name", "me");
  const commit = (file, lines, daysAgo, msg = "work") => {
    fs.writeFileSync(path.join(dir, file), lines.map((_, i) => `line ${lines[i]}`).join("\n") + "\n");
    g("add", "."); const d = new Date(NOW - daysAgo * DAY).toISOString();
    execFileSync("git", ["-C", dir, "commit", "-q", "-m", msg], { env: { ...process.env, GIT_AUTHOR_DATE: d, GIT_COMMITTER_DATE: d } });
    return g("rev-parse", "HEAD");
  };
  return { dir, g, commit };
}
const ten = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10];

test("work that is still there a week later survives; a heavy rewrite within two weeks is measured", () => {
  const r = repo();
  const a = r.commit("a.txt", ten, 20);
  r.commit("a.txt", [1, 2, 3, 4, 5], 15); // five of the ten lines removed within 14 days
  assert.deepEqual(survivalEvidence(r.dir, [a], { now: NOW }), { survived_7d: true, rewritten: 0.5 });
  const b = repo(); const sha = b.commit("b.txt", ten, 10); // old enough for survival, too young for the rewrite window
  assert.deepEqual(survivalEvidence(b.dir, [sha], { now: NOW }), { survived_7d: true });
});

test("a busy file does not make small, intact work look rewritten (blame, not deletions)", () => {
  const r = repo();
  r.commit("a.txt", Array.from({ length: 20 }, (_, i) => `base ${i}`), 30);
  const sha = r.commit("a.txt", [...Array.from({ length: 20 }, (_, i) => `base ${i}`), ...ten], 20); // the session adds ten lines
  r.commit("a.txt", [...ten], 15); // someone later removes all twenty base lines (more deletions than the session added)
  assert.deepEqual(survivalEvidence(r.dir, [sha], { now: NOW }), { survived_7d: true, rewritten: 0 });
});

test("work under a week old, or missing from this clone, reports nothing", () => {
  const r = repo(); const sha = r.commit("a.txt", ten, 3);
  assert.deepEqual(survivalEvidence(r.dir, [sha], { now: NOW }), {});
  assert.deepEqual(survivalEvidence(r.dir, ["0123456789abcdef0123456789abcdef01234567"], { now: NOW }), {});
  assert.deepEqual(survivalEvidence("", [sha], { now: NOW }), {});
});

test("a reverted commit did not survive", () => {
  const r = repo(); const sha = r.commit("a.txt", ten, 20);
  const d = new Date(NOW - 19 * DAY).toISOString();
  execFileSync("git", ["-C", r.dir, "revert", "--no-edit", sha], { env: { ...process.env, GIT_AUTHOR_DATE: d, GIT_COMMITTER_DATE: d }, stdio: "ignore" });
  assert.deepEqual(survivalEvidence(r.dir, [sha], { now: NOW }), { survived_7d: false });
});

test("unmerged and squash-merged work is unknown, never reported as lost", () => {
  const r = repo(); r.commit("base.txt", [1], 30);
  r.g("checkout", "-q", "-b", "feat"); const sha = r.commit("f.txt", ten, 20);
  r.g("checkout", "-q", "main");
  assert.deepEqual(survivalEvidence(r.dir, [sha], { now: NOW }), {}, "unmerged branch");
  const d = new Date(NOW - 18 * DAY).toISOString();
  r.g("merge", "--squash", "feat"); execFileSync("git", ["-C", r.dir, "commit", "-q", "-m", "squash"], { env: { ...process.env, GIT_AUTHOR_DATE: d, GIT_COMMITTER_DATE: d } });
  assert.deepEqual(survivalEvidence(r.dir, [sha], { now: NOW }), {}, "squash-merged: the original commit is not an ancestor, so we cannot tell");
});

test("work on the default branch counts even when another branch is checked out", () => {
  const r = repo(); const sha = r.commit("a.txt", ten, 10);
  r.g("checkout", "-q", "-b", "other"); // HEAD moved to a branch that still contains it; also main has it
  r.g("checkout", "-q", "--orphan", "lonely"); r.g("rm", "-rf", "-q", "."); r.commit("z.txt", [1], 9);
  assert.deepEqual(survivalEvidence(r.dir, [sha], { now: NOW }), { survived_7d: true });
});

test("the outcome payload carries committed plus whatever git proved", () => {
  assert.deepEqual(outcomeFor({}), { source: "client", committed: true });
  assert.deepEqual(outcomeFor({ surv: { survived_7d: true, rewritten: 0.1 } }), { source: "client", committed: true, survived_7d: true, rewritten: 0.1 });
});

test("work undone by hand, with no revert message, did not survive", () => {
  const r = repo(); r.commit("a.txt", ["base"], 30);
  const sha = r.commit("a.txt", ["base", ...ten], 20);
  r.commit("a.txt", ["base"], 18);
  assert.equal(survivalEvidence(r.dir, [sha], { now: NOW }).survived_7d, false);
});
