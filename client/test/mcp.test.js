import { test } from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import os from "node:os";
import fs from "node:fs";
import path from "node:path";
import { spawn } from "node:child_process";
import { generateKeyPairSync, sign } from "node:crypto";

// Runs the stdio MCP server against a stub API that signs its answers, and checks what an agent sees.

function stubApi() {
  const { publicKey, privateKey } = generateKeyPairSync("ed25519");
  const raw = publicKey.export({ format: "der", type: "spki" }).subarray(-32).toString("base64url");
  const seen = [];
  const srv = http.createServer((req, res) => {
    seen.push(req.url);
    const send = (obj, signed) => {
      const body = JSON.stringify(obj);
      const h = { "content-type": "application/json" };
      if (signed) {
        const ts = String(Math.floor(Date.now() / 1000));
        const sig = sign(null, Buffer.from(`ondorio-v1\n${ts}\n${req.url}\n${body}`), privateKey).toString("base64url");
        h["x-ondorio-signature"] = `v1; kid=k1; ts=${ts}; sig=${sig}`;
      }
      res.writeHead(200, h).end(body);
    };
    if (req.url.startsWith("/.well-known/ondorio-keys.json")) return send({ keys: [{ kid: "k1", public_key: raw }] });
    if (req.url.startsWith("/v1/preflight")) return send({ kind: "ondorio.preflight", confidence: "none", progress: { contributors: 1, needed: 3 } }, true);
    if (req.url.startsWith("/v1/me")) return send({ kind: "ondorio.me", recent: [{ receipt_id: "rc_x", pending: true }], summary: { pending_outcome: 1 } });
    res.writeHead(404).end("{}");
  });
  return new Promise((r) => srv.listen(0, "127.0.0.1", () => r({ srv, seen, url: `http://127.0.0.1:${srv.address().port}` })));
}

function mcpSession(env) {
  const child = spawn(process.execPath, [new URL("../ondorio.js", import.meta.url).pathname, "mcp"], { env: { ...process.env, ...env }, stdio: ["pipe", "pipe", "ignore"] });
  let buf = "";
  const waiting = new Map();
  child.stdout.on("data", (d) => {
    buf += d;
    let i;
    while ((i = buf.indexOf("\n")) >= 0) {
      const line = buf.slice(0, i); buf = buf.slice(i + 1);
      if (!line.trim()) continue;
      const m = JSON.parse(line);
      waiting.get(m.id)?.(m);
    }
  });
  let id = 0;
  const rpc = (method, params) => new Promise((resolve) => { const n = ++id; waiting.set(n, resolve); child.stdin.write(JSON.stringify({ jsonrpc: "2.0", id: n, method, params }) + "\n"); });
  return { rpc, close: () => child.kill() };
}

test("client MCP lists ondorio_me, passes period, and shows the signature check", async () => {
  const api = await stubApi();
  const cfg = fs.mkdtempSync(path.join(os.tmpdir(), "ondorio-mcp-"));
  const s = mcpSession({ ONDORIO_API: api.url, ONDORIO_KEY: "odk_testkey", XDG_CONFIG_HOME: cfg, ONDORIO_NO_USAGE: "1", ONDORIO_MODE: "cards" });
  try {
    const list = await s.rpc("tools/list");
    const names = list.result.tools.map((t) => t.name);
    assert.ok(names.includes("ondorio_me"), `tools: ${names}`);
    const pre = list.result.tools.find((t) => t.name === "ondorio_preflight");
    assert.deepEqual(pre.inputSchema.properties.period.enum, ["7d", "30d", "90d", "all"]);

    const me = await s.rpc("tools/call", { name: "ondorio_me", arguments: { pending_only: true, limit: 5 } });
    const meOut = JSON.parse(me.result.content[0].text);
    assert.equal(me.result.isError, false);
    assert.equal(meOut.recent[0].receipt_id, "rc_x");
    assert.ok(api.seen.includes("/v1/me?pending=1&limit=5"), api.seen.join(" "));

    const pf = await s.rpc("tools/call", { name: "ondorio_preflight", arguments: { task_type: "feature", variant: "code", period: "30d" } });
    const pfOut = JSON.parse(pf.result.content[0].text);
    assert.equal(pfOut.progress.contributors, 1);
    assert.deepEqual([pfOut.signature.verified, pfOut.signature.kid], [true, "k1"]);
    assert.ok(api.seen.some((u) => u.startsWith("/v1/preflight") && u.includes("period=30d")), api.seen.join(" "));
  } finally {
    s.close();
    api.srv.close();
    fs.rmSync(cfg, { recursive: true, force: true });
  }
});
