import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import http from "node:http";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { classifyPrompt, buildCard } from "../import.js";

const CLI = path.join(import.meta.dirname, "..", "ondorio.js");

function fixture() {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), "ondorio-import-"));
  const repo = path.join(home, "work", "secret-project");
  fs.mkdirSync(repo, { recursive: true });
  const g = (...a) => execFileSync("git", ["-C", repo, ...a], { stdio: "ignore" });
  g("init", "-q"); g("config", "user.email", "me@example.test"); g("config", "user.name", "me");
  const t0 = Date.now() - 10 * 86400000;
  fs.writeFileSync(path.join(repo, "a.go"), "package a\n");
  g("add", "."); execFileSync("git", ["-C", repo, "commit", "-q", "-m", "TOPSECRET message"], { env: { ...process.env, GIT_AUTHOR_DATE: new Date(t0 + 600000).toISOString(), GIT_COMMITTER_DATE: new Date(t0 + 600000).toISOString() }, stdio: "ignore" });
  const dir = path.join(home, ".claude", "projects", "-work-secret-project");
  fs.mkdirSync(dir, { recursive: true });
  const line = (o) => JSON.stringify(o);
  const log = [
    line({ type: "user", timestamp: new Date(t0).toISOString(), cwd: repo, message: { content: "fix the crash in TOPSECRET handler" } }),
    line({ type: "assistant", timestamp: new Date(t0 + 300000).toISOString(), message: { id: "m1", model: "claude-sonnet-5-5", usage: { input_tokens: 100, output_tokens: 20000, cache_read_input_tokens: 5 } } }),
    line({ type: "assistant", timestamp: new Date(t0 + 500000).toISOString(), message: { id: "m1", model: "claude-sonnet-5-5", usage: { input_tokens: 100, output_tokens: 20000 } } }),
  ].join("\n");
  fs.writeFileSync(path.join(dir, "s1.jsonl"), log + "\n");
  // s2: same repo, no keyword match, no commit; s3: outside any git repo
  const sess = (id, cwd, prompt, off) => [
    line({ type: "user", timestamp: new Date(t0 + off).toISOString(), cwd, message: { content: prompt } }),
    line({ type: "assistant", timestamp: new Date(t0 + off + 120000).toISOString(), message: { id: id + "m", model: "claude-opus-5", usage: { input_tokens: 10, output_tokens: 3000 } } }),
  ].join("\n") + "\n";
  fs.writeFileSync(path.join(dir, "s2.jsonl"), sess("s2", repo, "hello there friend", 5 * 86400000));
  const plain = path.join(home, "notes"); fs.mkdirSync(plain);
  fs.writeFileSync(path.join(dir, "s3.jsonl"), sess("s3", plain, "write a poem", 6 * 86400000));
  fs.writeFileSync(path.join(dir, "s4.jsonl"), sess("s4", plain, "draft an outreach email to Acme Corp (john@acme.com) proposing a partnership with Globex", 7 * 86400000));
  return home;
}

test("classifyPrompt is coarse and leaves unknowns unclassified", () => {
  assert.equal(classifyPrompt("fix the crash"), "bugfix");
  assert.equal(classifyPrompt("add unit tests for x"), "test");
  assert.equal(classifyPrompt("hello there"), undefined);
});

test("report is local, JSON, and carries no prompt or project text", () => {
  const home = fixture();
  const out = execFileSync("node", [CLI, "import", "--json"], { env: { ...process.env, HOME: home, XDG_CONFIG_HOME: path.join(home, ".config"), ONDORIO_API: "http://127.0.0.1:1" }, encoding: "utf8" });
  const j = JSON.parse(out);
  assert.equal(j.sessions, 4);
  assert.equal(j.code, 2);
  const bug = j.by_task.find((t) => t.key === "bugfix");
  assert.equal(bug.sessions, 1);
  assert.equal(bug.committed, 1);
  assert.ok(!/TOPSECRET|secret-project|Acme|acme|Globex/.test(out));
  assert.ok(j.by_task.find((t) => t.key === "everyday: marketing"), "business-development outreach is filed under marketing");
});

test("--exclude drops a project", () => {
  const home = fixture();
  const out = execFileSync("node", [CLI, "import", "--json", "--exclude=secret-project"], { env: { ...process.env, HOME: home, XDG_CONFIG_HOME: path.join(home, ".config") }, encoding: "utf8" });
  assert.equal(JSON.parse(out).sessions, 0);
});

test("everyday cards hold only enums and numbers", () => {
  const s = { variant: "normal", task: "marketing", model: "m", tok: { in: 1, out: 500, cached: 0 }, active: 90, start: Date.now() - 864e5 * 3, git: { isRepo: false } };
  const c = buildCard(s, "salt");
  assert.deepEqual(Object.keys(c).sort(), ["duration_s", "harness", "measured", "model", "occurred_at", "self_outcome", "task_type", "tokens", "v", "variant"]);
  assert.equal(c.self_outcome, "unknown");
});

test("cards contain only enums, numbers and a hash", () => {
  const s = { variant: "code", task: "bugfix", model: "m", tok: { in: 1, out: 20000, cached: 0 }, active: 120, start: Date.now() - 864e5 * 5, git: { commits: 1, remote: "git@h:secret/repo.git", scope: { files: "1", loc: "1-19" } } };
  const c = buildCard(s, "salt");
  assert.equal(c.self_outcome, "success");
  assert.match(c.repo_hash, /^[0-9a-f]{32}$/);
  assert.ok(!JSON.stringify(c).includes("secret"));
});

function mockServer(opts = {}) {
  const seen = { receipts: [], outcomes: [], devices: 0, batches: 0, deferOnce: !!opts.deferOnce };
  const srv = http.createServer((req, res) => {
    let b = ""; req.on("data", (c) => (b += c)); req.on("end", () => {
      const send = (code, o) => { res.writeHead(code, { "content-type": "application/json" }); res.end(JSON.stringify(o)); };
      if (req.url === "/v1/devices") { seen.devices++; return send(201, { device_key: "odk_test", device_id: "d1" }); }
      if (req.url === "/v1/receipts/batch") {
        if (opts.noBatch) return send(404, {});
        seen.batches++;
        const items = JSON.parse(b).items;
        const results = items.map((it, i) => {
          if (seen.deferOnce && i === items.length - 1) { seen.deferOnce = false; return { status: "deferred", retry_after_s: 1 }; }
          seen.receipts.push(it.card); if (it.outcome) seen.outcomes.push(it.outcome);
          return { status: "stored", receipt_id: "rc_" + seen.receipts.length, outcome: it.outcome ? "ok" : undefined };
        });
        return send(200, { results });
      }
      if (req.url === "/v1/receipts") { const j = JSON.parse(b); seen.receipts.push(j); return send(201, { receipt_id: "rc_" + seen.receipts.length }); }
      if (req.url === "/v1/outcomes") { seen.outcomes.push(JSON.parse(b)); return send(200, { ok: true }); }
      send(404, {});
    });
  });
  return new Promise((r) => srv.listen(0, "127.0.0.1", () => r({ srv, seen, url: "http://127.0.0.1:" + srv.address().port })));
}
const runCli = (args, env, input) => new Promise((resolve) => {
  const p = spawn("node", [CLI, ...args], { env: { ...process.env, ...env } });
  let o = "", e = ""; p.stdout.on("data", (c) => (o += c)); p.stderr.on("data", (c) => (e += c));
  if (input !== undefined) p.stdin.end(input);
  p.on("close", (code) => resolve({ code, out: o, err: e }));
});

test("--contribute --all sends code and everyday sessions anonymously (unclassified as other) and resumes without duplicates", async () => {
  const home = fixture();
  const { srv, seen, url } = await mockServer();
  const env = { HOME: home, XDG_CONFIG_HOME: path.join(home, ".config"), ONDORIO_API: url };
  const args = ["import", "--contribute", "--all", "--yes", "--gap-ms=0"];
  try {
    const r1 = await runCli(args, env);
    assert.equal(r1.code, 0, r1.err);
    assert.equal(seen.receipts.length, 4);
    assert.deepEqual(seen.receipts.map((c) => c.task_type).sort(), ["bugfix", "marketing", "other", "writing"]);
    assert.equal(seen.outcomes.length, 1);
    assert.match(r1.err, /everyday sessions[^\n]*: 2/);
    const payload = JSON.stringify(seen);
    assert.ok(!payload.match(/TOPSECRET|secret-project|hello there|poem|Acme|acme|Globex|outreach|john@/i), "no prompt text, names or addresses are sent");
    const everyday = seen.receipts.filter((c) => c.variant === "normal");
    assert.equal(everyday.length, 2);
    for (const c of everyday) { assert.equal(c.self_outcome, "unknown"); assert.ok(!c.repo_hash && !c.scope); }
    const r2 = await runCli(args, env);
    assert.equal(r2.code, 0, r2.err);
    assert.equal(seen.receipts.length, 4, "second run must not resend");
    assert.equal(seen.devices, 1);
  } finally { srv.close(); }
});

test("declining at the prompt sends nothing and registers no device", async () => {
  const home = fixture();
  const { srv, seen, url } = await mockServer();
  try {
    const r = await runCli(["import", "--contribute"], { HOME: home, XDG_CONFIG_HOME: path.join(home, ".config"), ONDORIO_API: url }, "n\n");
    assert.equal(r.code, 0);
    assert.equal(seen.receipts.length, 0);
    assert.equal(seen.devices, 0);
  } finally { srv.close(); }
});

test("batch path: one request carries all cards; a deferral is retried; old servers fall back to single posts", async () => {
  for (const opts of [{}, { deferOnce: true }, { noBatch: true }]) {
    const home = fixture();
    const { srv, seen, url } = await mockServer(opts);
    try {
      const r = await runCli(["import", "--contribute", "--all", "--yes", "--gap-ms=0"], { HOME: home, XDG_CONFIG_HOME: path.join(home, ".config"), ONDORIO_API: url });
      assert.equal(r.code, 0, r.err);
      assert.equal(seen.receipts.length, 4, JSON.stringify(opts) + r.err);
      assert.equal(seen.outcomes.length, 1);
      if (!opts.noBatch) assert.ok(seen.batches >= 1);
      else assert.equal(seen.batches, 0);
    } finally { srv.close(); }
  }
});

test("codex rollouts are imported as codex cards without prompt or path text", async () => {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), "ondorio-codex-"));
  const day = path.join(home, ".codex", "sessions", "2026", "01", "05"); fs.mkdirSync(day, { recursive: true });
  const plain = path.join(home, "notes"); fs.mkdirSync(plain);
  const t0 = Date.now() - 20 * 86400000, L = (o) => JSON.stringify(o);
  const log = [
    L({ timestamp: new Date(t0).toISOString(), type: "session_meta", payload: { id: "abc-1", cwd: plain } }),
    L({ timestamp: new Date(t0 + 1000).toISOString(), type: "response_item", payload: { type: "message", role: "developer", content: [{ type: "input_text", text: "dev instructions" }] } }),
    L({ timestamp: new Date(t0 + 2000).toISOString(), type: "response_item", payload: { type: "message", role: "user", content: [{ type: "input_text", text: "<environment_context>x</environment_context>" }] } }),
    L({ timestamp: new Date(t0 + 3000).toISOString(), type: "response_item", payload: { type: "message", role: "user", content: [{ type: "input_text", text: "draft a pitch for Initech about SECRETPLAN" }] } }),
    L({ timestamp: new Date(t0 + 4000).toISOString(), type: "turn_context", payload: { model: "gpt-5.5", cwd: plain } }),
    L({ timestamp: new Date(t0 + 90000).toISOString(), type: "event_msg", payload: { type: "token_count", info: { total_token_usage: { input_tokens: 1000, cached_input_tokens: 400, output_tokens: 500 } } } }),
  ].join("\n");
  fs.writeFileSync(path.join(day, "rollout-1.jsonl"), log + "\n");
  const env = { ...process.env, HOME: home, XDG_CONFIG_HOME: path.join(home, ".config"), ONDORIO_API: "http://127.0.0.1:1" };
  const out = execFileSync("node", [CLI, "import", "--json", "--source=codex"], { env, encoding: "utf8" });
  const j = JSON.parse(out);
  assert.equal(j.sessions, 1);
  assert.equal(j.by_model[0].key, "gpt-5.5");
  assert.ok(j.by_task.find((t) => t.key === "everyday: marketing"));
  assert.ok(!/SECRETPLAN|Initech|notes/.test(out));
  const { scan } = await import("../import.js");
  const r = await scan({ home, source: "codex" });
  const card = buildCard(r.sessions[0], "salt");
  assert.equal(card.harness, "codex");
  assert.deepEqual(card.tokens, { in: 600, out: 500, cached: 400 });
  assert.ok(!/SECRETPLAN|Initech/.test(JSON.stringify(card)));
});
