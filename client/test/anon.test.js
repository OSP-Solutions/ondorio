import { test } from "node:test";
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import fs from "node:fs";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const CLI = path.join(path.dirname(fileURLToPath(import.meta.url)), "..", "ondorio.js");
const run = (args, env, input) => new Promise((resolve) => {
  const p = spawn("node", [CLI, ...args], { env: { ...process.env, ONDORIO_KEY: "", ONDORIO_API: "", ONDORIO_SCOPE: "", ...env } });
  let o = "", e = ""; p.stdout.on("data", (c) => (o += c)); p.stderr.on("data", (c) => (e += c));
  p.stdin.end(input || "");
  p.on("close", (code) => resolve({ code, out: o, err: e }));
});
const home = () => { const h = fs.mkdtempSync(path.join(os.tmpdir(), "od-anon-")); return { HOME: h, XDG_CONFIG_HOME: path.join(h, ".config") }; };

function server() {
  const seen = { auth: [], bodies: [], urls: [] };
  const srv = http.createServer((req, res) => {
    let b = ""; req.on("data", (c) => (b += c)); req.on("end", () => {
      seen.auth.push(req.headers.authorization || ""); seen.urls.push(req.url); if (b) seen.bodies.push(JSON.parse(b));
      const send = (c, j) => { res.writeHead(c, { "content-type": "application/json" }); res.end(JSON.stringify(j)); };
      if (req.url === "/v1/devices") return send(201, { device_key: "odk_made", device_id: "dv_1" });
      if (req.url === "/v1/receipts") return send(201, { receipt_id: "rc_1", receipt_token: "ort_tok" });
      if (req.url === "/v1/outcomes") return send(201, { ok: true });
      if (req.url.startsWith("/v1/preflight")) return send(200, { models: [], confidence: "none" });
      send(404, {});
    });
  });
  return new Promise((r) => srv.listen(0, "127.0.0.1", () => r({ srv, seen, url: "http://127.0.0.1:" + srv.address().port })));
}

test("a receipt is sent anonymously (no key) and its token is kept locally for the outcome", async () => {
  const env = home(); const { srv, seen, url } = await server();
  try {
    const card = JSON.stringify({ variant: "normal", task_type: "writing", model: "m", harness: "h", self_outcome: "success" });
    const r = await run(["receipt"], { ...env, ONDORIO_API: url, ONDORIO_NO_USAGE: "1" }, card);
    assert.equal(r.code, 0, r.err);
    assert.equal(seen.auth[seen.urls.indexOf("/v1/receipts")], "", "no Authorization header");
    assert.ok(!seen.urls.includes("/v1/devices"), "no device is created");
    const tokens = JSON.parse(fs.readFileSync(path.join(env.XDG_CONFIG_HOME, "ondorio", "receipt-tokens.json"), "utf8"));
    assert.equal(tokens.rc_1, "ort_tok");
    assert.ok(!fs.existsSync(path.join(env.XDG_CONFIG_HOME, "ondorio", "device.json")));
  } finally { srv.close(); }
});

test("config set/get/list validates values and the api setting redirects the client", async () => {
  const env = home(); const { srv, seen, url } = await server();
  try {
    assert.equal((await run(["config", "set", "scope", "team"], env)).code, 1);
    assert.equal((await run(["config", "set", "api", "not a url"], env)).code, 1);
    assert.equal((await run(["config", "set", "api", url], env)).code, 0);
    assert.equal((await run(["config", "get", "api"], env)).out.trim(), url);
    assert.match((await run(["config", "list"], env)).out, /identity = \(default\)/);
    const p = await run(["preflight", "bugfix"], { ...env, ONDORIO_NO_USAGE: "1" });
    assert.equal(p.code, 0, p.err);
    assert.ok(seen.urls.some((u) => u.startsWith("/v1/preflight")), "the configured server was used");
  } finally { srv.close(); }
});

test("scope me and `me` explain that a device key is needed when anonymous; key setup creates one on request", async () => {
  const env = home(); const { srv, seen, url } = await server();
  const e = { ...env, ONDORIO_API: url, ONDORIO_NO_USAGE: "1" };
  try {
    const m = await run(["me"], e);
    assert.equal(m.code, 1); assert.match(m.err, /anonymous.*key setup/s);
    const s = await run(["preflight", "bugfix"], { ...e, ONDORIO_SCOPE: "me" });
    assert.equal(s.code, 1); assert.match(s.err, /scope me/);
    assert.match((await run(["key", "show"], e)).out, /no device key/);
    const k = await run(["key", "setup"], e);
    assert.equal(k.code, 0, k.err);
    assert.match((await run(["key", "show"], e)).out, /dv_1/);
    await run(["preflight", "bugfix"], { ...e, ONDORIO_SCOPE: "me" });
    assert.ok(seen.urls.some((u) => u.includes("scope=me")));
    assert.equal(seen.auth[seen.auth.length - 1], "Bearer odk_made");
    assert.equal((await run(["key", "forget"], e)).code, 1, "forgetting needs --yes");
  } finally { srv.close(); }
});
