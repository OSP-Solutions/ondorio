import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import fs from "node:fs";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { scan, survivalEvidence } from "../import.js";

const CLI = path.join(path.dirname(fileURLToPath(import.meta.url)), "..", "ondorio.js");
const DAY = 86400, ago = (days) => new Date(Date.now() - days * DAY * 1000).toISOString();

// A scratch repository, a mock API, and a stand-in for `gh` that answers from a file (or fails, as when not signed in).
async function setup({ remote = true } = {}) {
  const h = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), "od-outcome-")));
  const repo = path.join(h, "repo"), bin = path.join(h, "bin"), config = path.join(h, ".config", "ondorio");
  fs.mkdirSync(repo); fs.mkdirSync(bin);
  fs.writeFileSync(path.join(bin, "gh"), `#!/usr/bin/env node
const fs = require("fs"); let g; try { g = JSON.parse(fs.readFileSync(${JSON.stringify(path.join(h, "gh.json"))})); } catch { process.exit(1); }
console.log(JSON.stringify(process.argv[2] === "run" ? g.runs : g.prs));
`, { mode: 0o755 });
  const git = (args, date, cwd = repo) => execFileSync("git", ["-c", "user.name=t", "-c", "user.email=t@example.test", ...args], { cwd, encoding: "utf8", stdio: ["ignore", "pipe", "ignore"], env: { ...process.env, ...(date ? { GIT_AUTHOR_DATE: date, GIT_COMMITTER_DATE: date } : {}) } }).trim();
  const write = (file, text = "x\n", cwd = repo) => { fs.mkdirSync(path.dirname(path.join(cwd, file)), { recursive: true }); fs.writeFileSync(path.join(cwd, file), text); };
  const commit = (file, daysAgo = 0, text, cwd = repo) => { write(file, text, cwd); git(["add", "-A"], null, cwd); git(["commit", "-q", "-m", file], ago(daysAgo), cwd); return git(["rev-parse", "HEAD"], null, cwd); };
  git(["init", "-q", "-b", "main"]);
  const seen = { receipts: [], outcomes: [], status: 201 };
  const srv = http.createServer((req, res) => {
    let b = ""; req.on("data", (c) => (b += c)); req.on("end", () => {
      if (req.url === "/v1/receipts") seen.receipts.push(JSON.parse(b));
      if (req.url === "/v1/outcomes") seen.outcomes.push(JSON.parse(b));
      res.writeHead(seen.status, { "content-type": "application/json" });
      res.end(JSON.stringify({ receipt_id: "rc_" + seen.receipts.length, receipt_token: "ort_t" }));
    });
  });
  await new Promise((r) => srv.listen(0, "127.0.0.1", r));
  const env = { ...process.env, HOME: h, XDG_CONFIG_HOME: path.join(h, ".config"), PATH: bin + path.delimiter + process.env.PATH, ONDORIO_API: "http://127.0.0.1:" + srv.address().port, ONDORIO_KEY: "", ONDORIO_SCOPE: "", ONDORIO_MODE: "", ONDORIO_NO_USAGE: "1", CLAUDE_CODE_SESSION_ID: "" };
  const run = (args, cwd = repo, input = "", extra = {}) => new Promise((resolve) => {
    const p = spawn("node", [CLI, ...args], { cwd, env: { ...env, ...extra } });
    let o = "", e = ""; p.stdout.on("data", (c) => (o += c)); p.stderr.on("data", (c) => (e += c));
    p.stdin.end(input);
    p.on("close", (code) => resolve({ code, out: o, err: e }));
  });
  const json = async (...a) => { const r = await run(...a); assert.equal(r.code, 0, r.err); return JSON.parse(r.out); };
  const receipt = (cwd = repo, extra) => json(["receipt"], cwd, JSON.stringify({ task_type: "feature", model: "m", harness: "h", self_outcome: "success" }), extra);
  const settle = (cwd = repo, extra) => json(["settle"], cwd, "", extra);
  const file = path.join(repo, ".git", "ondorio", "pending.json");
  const pending = () => JSON.parse(fs.readFileSync(file, "utf8"));
  // moves every pending entry into the past, so the waiting periods can be tested without waiting
  const age = (days) => fs.writeFileSync(file, JSON.stringify(pending().map((e) => ({ ...e, ts: Math.floor(Date.now() / 1000) - days * DAY }))));
  const signals = () => seen.outcomes.splice(0).map(({ receipt_id, source, receipt_token, ...s }) => s);
  const gh = (runs, prs = []) => fs.writeFileSync(path.join(h, "gh.json"), JSON.stringify({ runs, prs }));
  if (remote) commit("base", 40);
  return { h, repo, config, git, write, commit, run, receipt, settle, file, pending, age, signals, gh, seen, env, close: () => srv.close() };
}
const done = (conclusion) => ({ status: "completed", conclusion });
const withRepo = (name, fn, opts) => test(name, async () => { const t = await setup(opts); try { await fn(t); } finally { t.close(); } });

withRepo("the first changed file keeps its whole name, and new directories, renames and odd names are matched", async (t) => {
  t.commit("a.js", 39); t.commit("old name.js", 39);
  t.write("a.js", "changed\n"); t.git(["mv", "old name.js", "né \"w\".js"]); t.write("pkg/x.js"); t.write(".ondorio/backup/y");
  await t.receipt();
  assert.deepEqual([...t.pending()[0].dirty].sort(), ["a.js", "né \"w\".js", "old name.js", "pkg/x.js"].sort());
  t.git(["reset", "-q"]); t.git(["checkout", "-q", "."]); fs.rmSync(path.join(t.repo, "né \"w\".js"));
  t.git(["add", "pkg/x.js"]); t.git(["commit", "-q", "-m", "pkg"]);
  await t.settle();
  assert.deepEqual(t.signals(), [{ committed: true }]);
});

test("an unmerged commit is unknown even while its branch is checked out", async () => {
  const t = await setup();
  try {
    t.git(["checkout", "-q", "-b", "feat"]);
    const sha = t.commit("f.js", 20);
    assert.deepEqual(survivalEvidence(t.repo, [sha]), {});
    t.git(["checkout", "-q", "main"]); t.git(["merge", "-q", "--no-ff", "feat", "-m", "merge"], ago(19));
    assert.deepEqual(survivalEvidence(t.repo, [sha]), { survived_7d: true, rewritten: 0 });
  } finally { t.close(); }
});

test("no rewritten share is guessed when blame cannot answer", async () => {
  const t = await setup();
  try {
    for (let i = 0; i < 61; i++) t.write(`f${i}.js`);
    const sha = t.commit("last.js", 20);
    assert.deepEqual(survivalEvidence(t.repo, [sha]), { survived_7d: true });
  } finally { t.close(); }
});

withRepo("CI waits for every run, ignores skipped ones, and a later merge is still recorded", async (t) => {
  t.write("w.js"); await t.receipt(); t.git(["checkout", "-q", "-b", "feat"]); t.commit("w.js");
  t.age(2);
  t.gh([done("failure"), { status: "in_progress", conclusion: "" }]);
  await t.settle();
  assert.deepEqual(t.signals(), [{ committed: true }]);
  t.gh([done("success"), done("cancelled")]);
  await t.settle();
  assert.deepEqual(t.signals(), [], "cancelled is unknown, not a failure");
  t.gh([done("success"), done("skipped"), done("neutral")]);
  await t.settle();
  assert.deepEqual(t.signals(), [{ ci_passed: true }]);
  t.gh([done("success")], [{ number: 1 }]);
  await t.settle();
  assert.deepEqual(t.signals(), [{ pr_merged: true }]);
  await t.settle();
  assert.deepEqual(t.signals(), [], "nothing is sent twice");
});

withRepo("a real failure is a failure; a full page of successful runs is unknown", async (t) => {
  t.write("w.js"); await t.receipt(); t.commit("w.js"); t.age(2);
  t.gh(Array(500).fill(done("success")));
  await t.settle();
  assert.deepEqual(t.signals(), [{ committed: true }]);
  t.gh([done("cancelled"), done("failure")]);
  await t.settle();
  assert.deepEqual(t.signals(), [{ ci_passed: false }]);
});

withRepo("not committed is only reported after seven days", async (t) => {
  t.write("w.js"); await t.receipt();
  t.age(6); await t.settle();
  assert.deepEqual(t.signals(), []);
  t.age(8); assert.equal((await t.settle()).pending, 0);
  assert.deepEqual(t.signals(), [{ committed: false }]);
});

withRepo("a clean tree with an old HEAD reports nothing, even after an unrelated commit", async (t) => {
  assert.equal((await t.receipt()).pending, undefined);
  t.commit("unrelated.js");
  assert.equal((await t.settle()).settled, 0);
  assert.deepEqual(t.signals(), []);
});

withRepo("a commit made just before the receipt is still credited", async (t) => {
  t.commit("w.js"); await t.receipt(); await t.settle();
  assert.deepEqual(t.signals(), [{ committed: true }]);
});

withRepo("the branch is remembered; a deleted branch is unknown, not uncommitted", async (t) => {
  t.git(["checkout", "-q", "-b", "feat"]); t.write("w.js"); await t.receipt();
  assert.equal(t.pending()[0].branch, "feat");
  t.commit("w.js"); t.git(["checkout", "-q", "main"]);
  await t.settle();
  assert.deepEqual(t.signals(), [{ committed: true }]);
  t.git(["checkout", "-q", "-b", "gone"]); t.write("z.js"); await t.receipt();
  fs.rmSync(path.join(t.repo, "z.js")); t.git(["checkout", "-q", "main"]); t.git(["branch", "-q", "-D", "gone"]);
  t.age(8); await t.settle();
  assert.ok(!t.signals().some((s) => s.committed === false));
});

withRepo("work committed on another local branch is not reported as uncommitted", async (t) => {
  t.write("w.js"); await t.receipt();
  t.git(["checkout", "-q", "-b", "later"]); t.commit("w.js"); t.git(["checkout", "-q", "main"]);
  t.age(8); await t.settle();
  assert.deepEqual(t.signals(), []);
});

withRepo("pending entries live in the shared git directory, and the old file is moved there", async (t) => {
  const wt = path.join(t.h, "wt");
  t.git(["worktree", "add", "-q", "-b", "side", wt]);
  t.write("w.js", "x\n", wt); await t.receipt(wt);
  t.commit("w.js", 0, "x\n", wt); t.git(["worktree", "remove", "--force", wt]);
  t.write(".ondorio/pending.json", JSON.stringify([{ receipt_id: "rc_old", ts: Math.floor(Date.now() / 1000), head0: null, dirty: ["base"], reported: {} }]));
  await t.settle();
  assert.ok(t.signals().some((s) => s.committed === true), "the removed worktree's entry is settled from the main one");
  assert.ok(!fs.existsSync(path.join(t.repo, ".ondorio", "pending.json")));
  assert.ok(t.pending().some((e) => e.receipt_id === "rc_old"));
});

withRepo("dropped cards are counted, and an unwritable unsent file is explained", async (t) => {
  const unsent = path.join(t.config, "unsent.json"), old = { local: "q_1", ts: 0, card: {}, reported: {} };
  fs.mkdirSync(t.config, { recursive: true });
  fs.writeFileSync(unsent, JSON.stringify([old]));
  const r = await t.settle();
  assert.equal(r.dropped, 1); assert.match(r.note, /given up/);
  fs.writeFileSync(unsent, JSON.stringify([{ ...old, ts: Math.floor(Date.now() / 1000) }]));
  fs.chmodSync(unsent, 0o400);
  const s = await t.settle();
  assert.match(s.note, /cannot write .*unsent\.json/);
  assert.equal(t.seen.receipts.length, 0, "not sent when it could not be taken off the list");
  const q = await t.run(["receipt"], t.h, JSON.stringify({ variant: "normal", task_type: "writing", model: "m", harness: "h", self_outcome: "success" }), { ONDORIO_API: "http://127.0.0.1:1" });
  assert.equal(q.code, 1);
});

withRepo("unreadable CI results are mentioned once, and not by a quiet settle", async (t) => {
  t.write("w.js"); await t.receipt(); t.commit("w.js"); t.age(2);
  assert.doesNotMatch((await t.run(["settle", "--quiet"])).out, /gh/);
  assert.match((await t.settle()).note, /`gh` is missing/);
  assert.equal((await t.settle()).note, undefined);
});

withRepo("size ignores lockfiles, tests are recognised by convention, and server code under web/ is not frontend", async (t) => {
  t.commit("docs/spec-latest.md", 39); t.commit("contest.js", 39);
  t.write("web/server.go", "a\n"); t.write("package-lock.json", "x\n".repeat(5000));
  await t.receipt();
  const { scope } = t.seen.receipts.at(-1);
  assert.deepEqual([scope.files, scope.loc, scope.layers, scope.had_tests, scope.greenfield], ["1", "1-19", ["backend"], false, true]);
  t.write("app_test.go"); t.git(["add", "app_test.go"]); await t.receipt();
  assert.equal(t.seen.receipts.at(-1).scope.had_tests, true);
  const clone = path.join(t.h, "clone");
  execFileSync("git", ["clone", "-q", "--depth", "1", "file://" + t.repo, clone]);
  t.write("w.js", "x\n", clone); await t.receipt(clone);
  assert.equal(t.seen.receipts.at(-1).scope.greenfield, undefined);
});

test("subagent logs count toward tokens, live and on import, each message once", async () => {
  const t = await setup();
  try {
    const dir = path.join(t.h, ".claude", "projects", t.repo.replace(/[^a-zA-Z0-9]/g, "-"));
    const at = (s) => new Date(Date.now() + s * 1000).toISOString();
    const line = (id, out, s = 1) => JSON.stringify({ type: "assistant", timestamp: at(s), message: { id, model: "claude-x", usage: { input_tokens: 1, output_tokens: out } } }) + "\n";
    const env = { ONDORIO_NO_USAGE: "", CLAUDE_CODE_SESSION_ID: "s1" };
    await t.run(["preflight", "feature"], t.repo, "", env);
    fs.mkdirSync(path.join(dir, "s1", "subagents"), { recursive: true });
    fs.writeFileSync(path.join(dir, "s1.jsonl"), JSON.stringify({ type: "user", timestamp: at(0), cwd: t.h, message: { content: "fix the crash here" } }) + "\n" + line("a", 10));
    fs.writeFileSync(path.join(dir, "s1", "subagents", "agent-1.jsonl"), line("b", 5) + line("a", 10));
    await t.receipt(t.repo, env);
    assert.equal(t.seen.receipts.at(-1).tokens.out, 15);
    const old = new Date(Date.now() - 5 * 3600 * 1000).toISOString();
    for (const f of ["s1.jsonl", "s1/subagents/agent-1.jsonl"]) fs.writeFileSync(path.join(dir, f), fs.readFileSync(path.join(dir, f), "utf8").replace(/"timestamp":"[^"]*"/g, `"timestamp":"${old}"`));
    const { sessions } = await scan({ home: t.h, source: "claude" });
    assert.equal(sessions.length, 1);
    assert.equal(sessions[0].tok.out, 15);
  } finally { t.close(); }
});
