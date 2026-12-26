import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import fs from "node:fs";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const CLI = path.join(path.dirname(fileURLToPath(import.meta.url)), "..", "ondorio.js");
const run = (args, cwd, env, input) => new Promise((resolve) => {
  const p = spawn("node", [CLI, ...args], { cwd, env: { ...process.env, ONDORIO_KEY: "", ONDORIO_SCOPE: "", ONDORIO_MODE: "", ONDORIO_REPO_SALT: "", ONDORIO_NO_USAGE: "1", ...env } });
  let o = "", e = ""; p.stdout.on("data", (c) => (o += c)); p.stderr.on("data", (c) => (e += c));
  p.stdin.end(input || "");
  p.on("close", (code) => resolve({ code, out: o, err: e }));
});
const read = (p) => JSON.parse(fs.readFileSync(p, "utf8"));
const card = JSON.stringify({ variant: "code", task_type: "feature", model: "m", harness: "h", self_outcome: "success" });

async function setup() {
  const h = fs.mkdtempSync(path.join(os.tmpdir(), "od-del-"));
  const repo = path.join(h, "repo");
  fs.mkdirSync(repo);
  execFileSync("git", ["init", "-q"], { cwd: repo });
  fs.writeFileSync(path.join(repo, "work.js"), "x\n");
  const api = { status: 200, seen: [] };
  const srv = http.createServer((req, res) => {
    let b = ""; req.on("data", (c) => (b += c)); req.on("end", () => {
      const send = (c, j) => { res.writeHead(c, { "content-type": "application/json" }); res.end(JSON.stringify(j)); };
      if (req.method === "DELETE") { api.seen.push({ url: req.url, auth: req.headers.authorization, body: b ? JSON.parse(b) : undefined }); return send(api.status, api.status === 200 ? { deleted: true } : { error: "no" }); }
      send(201, { receipt_id: "rc_1", ...(req.headers.authorization ? {} : { receipt_token: "ort_tok" }) });
    });
  });
  await new Promise((r) => srv.listen(0, "127.0.0.1", r));
  const config = path.join(h, ".config", "ondorio");
  return { repo, config, api, srv, pending: path.join(repo, ".git", "ondorio", "pending.json"),
    env: { HOME: h, XDG_CONFIG_HOME: path.join(h, ".config"), ONDORIO_API: "http://127.0.0.1:" + srv.address().port } };
}

test("delete removes an anonymous receipt with its saved token, and the local records of it", async () => {
  const t = await setup();
  try {
    assert.equal((await run(["receipt"], t.repo, t.env, card)).code, 0);
    const refused = await run(["delete", "rc_1"], t.repo, t.env);
    assert.equal(refused.code, 1); assert.match(refused.err, /--yes/);
    assert.equal(t.api.seen.length, 0);
    for (const [status, said] of [[403, /refused/], [404, /no receipt/], [405, /cannot delete single receipts/]]) {
      t.api.status = status;
      const r = await run(["delete", "rc_1", "--yes"], t.repo, t.env);
      assert.equal(r.code, 1); assert.match(r.err, said);
      assert.equal(read(t.pending).length, 1, "kept when nothing was deleted");
    }
    t.api.status = 200; t.api.seen.length = 0;
    // a device key set up since then does not replace the token
    const r = await run(["delete", "rc_1", "--yes"], t.repo, { ...t.env, ONDORIO_KEY: "odk_later" });
    assert.equal(r.code, 0, r.err);
    assert.deepEqual(JSON.parse(r.out), { deleted: true });
    assert.deepEqual(t.api.seen, [{ url: "/v1/receipts/rc_1", auth: undefined, body: { receipt_token: "ort_tok" } }]);
    assert.deepEqual(read(t.pending), []);
    assert.deepEqual(read(path.join(t.config, "receipt-tokens.json")), {});
    assert.ok(!fs.existsSync(path.join(t.config, "settle.lock")));
  } finally { t.srv.close(); }
});

test("delete sends the device key for a keyed receipt, and needs a key or a token", async () => {
  const t = await setup();
  try {
    const none = await run(["delete", "rc_9", "--yes"], t.repo, t.env);
    assert.equal(none.code, 1); assert.match(none.err, /nothing here shows/);
    const env = { ...t.env, ONDORIO_KEY: "odk_mine" };
    assert.equal((await run(["receipt"], t.repo, env, card)).code, 0);
    assert.equal((await run(["delete", "rc_1", "--yes"], t.repo, env)).code, 0);
    assert.deepEqual(t.api.seen, [{ url: "/v1/receipts/rc_1", auth: "Bearer odk_mine", body: undefined }]);
    assert.deepEqual(read(t.pending), []);
  } finally { t.srv.close(); }
});

test("delete drops a card that was never sent, without calling the server", async () => {
  const t = await setup();
  try {
    fs.mkdirSync(path.dirname(t.pending), { recursive: true });
    fs.writeFileSync(t.pending, JSON.stringify([{ local: "q_1", ts: Math.floor(Date.now() / 1000), card: {}, reported: {} }]));
    const r = await run(["delete", "q_1", "--yes"], t.repo, t.env);
    assert.equal(r.code, 0, r.err);
    assert.equal(JSON.parse(r.out).unsent, true);
    assert.deepEqual(read(t.pending), []);
    assert.equal(t.api.seen.length, 0);
  } finally { t.srv.close(); }
});
