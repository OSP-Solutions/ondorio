import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import { createHmac } from "node:crypto";
import fs from "node:fs";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const CLI = path.join(path.dirname(fileURLToPath(import.meta.url)), "..", "ondorio.js");
const run = (args, cwd, env, input) => new Promise((resolve) => {
  const p = spawn("node", [CLI, ...args], { cwd, env: { ...process.env, ONDORIO_KEY: "", ONDORIO_SCOPE: "", ONDORIO_MODE: "", ONDORIO_NO_USAGE: "1", ...env } });
  let o = "", e = ""; p.stdout.on("data", (c) => (o += c)); p.stderr.on("data", (c) => (e += c));
  p.stdin.end(input || "");
  p.on("close", (code) => resolve({ code, out: o, err: e }));
});
const json = (r) => { assert.equal(r.code, 0, r.err); return JSON.parse(r.out); };

function setup() {
  const h = fs.mkdtempSync(path.join(os.tmpdir(), "od-queue-"));
  const repo = path.join(h, "repo");
  fs.mkdirSync(repo);
  execFileSync("git", ["init", "-q"], { cwd: repo });
  return { repo, config: path.join(h, ".config", "ondorio"), env: { HOME: h, XDG_CONFIG_HOME: path.join(h, ".config") } };
}

function server(status = 201) {
  const seen = { receipts: [] };
  const srv = http.createServer((req, res) => {
    let b = ""; req.on("data", (c) => (b += c)); req.on("end", () => {
      if (req.url === "/v1/receipts") seen.receipts.push(JSON.parse(b));
      res.writeHead(status, { "content-type": "application/json" });
      res.end(JSON.stringify(status < 300 ? { receipt_id: "rc_" + seen.receipts.length, receipt_token: "ort_t" } : { error: "no" }));
    });
  });
  return new Promise((r) => srv.listen(0, "127.0.0.1", () => r({ srv, seen, url: "http://127.0.0.1:" + srv.address().port })));
}

// a port that was just free, so nothing is listening (fetch refuses low "bad ports" without trying to connect)
const deadPort = await new Promise((r) => { const s = http.createServer().listen(0, "127.0.0.1", () => { const { port } = s.address(); s.close(() => r(port)); }); });
const DEAD = { ONDORIO_API: "http://127.0.0.1:" + deadPort };
const card = (variant) => JSON.stringify({ variant, task_type: variant === "code" ? "feature" : "writing", model: "m", harness: "h", self_outcome: "success" });
const read = (p) => JSON.parse(fs.readFileSync(p, "utf8"));

for (const variant of ["code", "normal"]) {
  test(`an unreachable server keeps a ${variant} card and the next settle sends it exactly once`, async () => {
    const { repo, config, env } = setup();
    const file = variant === "code" ? path.join(repo, ".git", "ondorio", "pending.json") : path.join(config, "unsent.json");
    fs.writeFileSync(path.join(repo, "work.js"), "x\n"); // uncommitted work, so there is something to check later
    const q = json(await run(["receipt"], repo, { ...env, ...DEAD }, card(variant)));
    assert.equal(q.queued, true);
    assert.equal(read(file).length, 1);
    assert.equal(json(await run(["settle"], repo, { ...env, ...DEAD })).pending, 1, "still unreachable: kept");
    const { srv, seen, url } = await server();
    try {
      assert.equal(json(await run(["settle"], repo, { ...env, ONDORIO_API: url })).sent, 1);
      await run(["settle"], repo, { ...env, ONDORIO_API: url });
      assert.equal(seen.receipts.length, 1);
      assert.ok(seen.receipts[0].occurred_at, "the server is told when the work happened");
      const left = read(file);
      if (variant === "code") { assert.equal(left[0].receipt_id, "rc_1"); assert.ok(!left[0].card, "now an ordinary pending receipt"); }
      else assert.deepEqual(left, []);
      assert.ok(!fs.existsSync(path.join(config, "settle.lock")));
    } finally { srv.close(); }
  });
}

test("a rejected card is not queued", async () => {
  const { repo, env } = setup();
  const { srv, url } = await server(400);
  try {
    assert.equal((await run(["receipt"], repo, { ...env, ONDORIO_API: url }, card("code"))).code, 1);
    assert.ok(!fs.existsSync(path.join(repo, ".git", "ondorio", "pending.json")));
  } finally { srv.close(); }
});

test("a card the server may have stored is queued and resent with the same client_id", async () => {
  const { repo, env } = setup();
  const failing = await server(500);
  try {
    assert.equal(json(await run(["receipt"], repo, { ...env, ONDORIO_API: failing.url }, card("code"))).queued, true);
  } finally { failing.srv.close(); }
  const { srv, seen, url } = await server();
  try {
    await run(["settle"], repo, { ...env, ONDORIO_API: url });
    assert.equal(seen.receipts.length, 1);
    assert.match(JSON.stringify(seen.receipts[0]), /"client_id":"[0-9a-f]{32}"/);
  } finally { srv.close(); }
});

test("a settle that finds another one running sends nothing", async () => {
  const { repo, config, env } = setup();
  await run(["receipt"], repo, { ...env, ...DEAD }, card("code"));
  fs.mkdirSync(config, { recursive: true });
  fs.writeFileSync(path.join(config, "settle.lock"), "1");
  const { srv, seen, url } = await server();
  try {
    assert.equal(json(await run(["settle"], repo, { ...env, ONDORIO_API: url })).pending, 1);
    assert.equal(seen.receipts.length, 0);
  } finally { srv.close(); }
});

test("settle reports squash-merged work as unknown, not lost", async () => {
  const { repo, env } = setup();
  const day = 86400000, old = (n) => new Date(Date.now() - n * day).toISOString();
  const g = (date, ...a) => execFileSync("git", ["-c", "user.name=t", "-c", "user.email=t@example.test", ...a], { cwd: repo, encoding: "utf8", env: { ...process.env, GIT_AUTHOR_DATE: date, GIT_COMMITTER_DATE: date }, stdio: ["ignore", "pipe", "ignore"] }).trim();
  const commit = (file, date) => { fs.writeFileSync(path.join(repo, file), "x\n"); g(date, "add", file); g(date, "commit", "-q", "-m", file); return g(date, "rev-parse", "HEAD"); };
  g(old(30), "checkout", "-q", "-b", "main");
  commit("base", old(30));
  g(old(20), "checkout", "-q", "-b", "feat");
  const sha = commit("f", old(20));
  g(old(20), "checkout", "-q", "main");
  commit("f", old(19)); // the squash
  const file = path.join(repo, ".ondorio", "pending.json");
  fs.mkdirSync(path.dirname(file));
  fs.writeFileSync(file, JSON.stringify([{ receipt_id: "rc_s", token: "ort_t", ts: Math.floor(Date.now() / 1000) - 20 * 86400, sha, reported: { committed: true, ci: true } }]));
  const sent = [];
  const srv = http.createServer((req, res) => { let b = ""; req.on("data", (c) => (b += c)); req.on("end", () => { sent.push(JSON.parse(b || "{}")); res.writeHead(201); res.end("{}"); }); });
  await new Promise((r) => srv.listen(0, "127.0.0.1", r));
  try {
    assert.equal((await run(["settle"], repo, { ...env, ONDORIO_API: "http://127.0.0.1:" + srv.address().port })).code, 0);
    assert.ok(sent.every((x) => !("survived_7d" in x) && !("rewritten" in x)), "neither survived:false nor rewritten:1 is sent");
  } finally { srv.close(); }
});

test("the repository salt is the machine's own or the team's, never derived from ONDORIO_KEY", async () => {
  const URL_ = "https://example.test/a/b.git";
  const machine = () => { const m = setup(); execFileSync("git", ["remote", "add", "origin", URL_], { cwd: m.repo }); return m; };
  const hashFrom = async ({ repo, env }, extra) => {
    const { srv, seen, url } = await server();
    try { json(await run(["receipt"], repo, { ...env, ONDORIO_API: url, ONDORIO_KEY: "odk_one", ONDORIO_REPO_SALT: "", ...extra }, card("code"))); assert.ok(!JSON.stringify(seen.receipts[0]).includes("team-secret")); return seen.receipts[0].repo_hash; }
    finally { srv.close(); }
  };
  const hmac = (salt) => createHmac("sha256", salt).update(URL_).digest("hex").slice(0, 32);
  const a = machine(), b = machine();
  const first = await hashFrom(a);
  assert.match(first, /^[0-9a-f]{32}$/);
  assert.equal(await hashFrom(a), first, "stable on one machine");
  assert.equal(await hashFrom(a, { ONDORIO_KEY: "odk_two" }), first, "the key plays no part");
  assert.notEqual(await hashFrom(b), first, "another machine with the same key has its own salt");
  const fromKey = createHmac("sha256", "odk_one").update("ondorio-repo-salt").digest("hex").slice(0, 32);
  assert.notEqual(first, hmac(fromKey), "the server, knowing the key, cannot recompute it");
  assert.equal(first, hmac(read(path.join(a.config, "repo-salt.json")).salt));
  const team = await hashFrom(a, { ONDORIO_REPO_SALT: "team-secret" });
  assert.equal(team, hmac("team-secret"));
  assert.equal(await hashFrom(b, { ONDORIO_REPO_SALT: "team-secret\n" }), team, "members match, whatever their salt files say");
  assert.ok(!fs.readdirSync(a.config).some((f) => fs.readFileSync(path.join(a.config, f), "utf8").includes("team-secret")), "the team secret is not saved");
});
