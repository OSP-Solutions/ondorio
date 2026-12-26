import { test } from "node:test";
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { generateKeyPairSync, sign } from "node:crypto";
import fs from "node:fs";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const CLI = path.join(path.dirname(fileURLToPath(import.meta.url)), "..", "ondorio.js");
const run = (args, env) => new Promise((resolve) => {
  const p = spawn("node", [CLI, ...args], { env: { ...process.env, ONDORIO_KEY: "", ONDORIO_SCOPE: "", ONDORIO_MODE: "", ONDORIO_NO_USAGE: "1", ...env } });
  let e = ""; p.stdout.resume(); p.stderr.on("data", (c) => (e += c));
  p.on("close", (code) => resolve({ code, err: e }));
});

test("once a server has signed, an answer with the signature removed is refused", async () => {
  const { publicKey, privateKey } = generateKeyPairSync("ed25519");
  const raw = publicKey.export({ format: "der", type: "spki" }).subarray(-32).toString("base64url");
  let signed = true, ts = Math.floor(Date.now() / 1000);
  const srv = http.createServer((req, res) => {
    const body = JSON.stringify(req.url.startsWith("/.well-known/") ? { keys: [{ kid: "k1", public_key: raw }] } : { models: [] });
    const h = { "content-type": "application/json" };
    if (signed) h["x-ondorio-signature"] = `v1; kid=k1; ts=${ts}; sig=${sign(null, Buffer.from(`ondorio-v1\n${ts}\n${req.url}\n${body}`), privateKey).toString("base64url")}`;
    res.writeHead(200, h).end(body);
  });
  await new Promise((r) => srv.listen(0, "127.0.0.1", r));
  const h = fs.mkdtempSync(path.join(os.tmpdir(), "od-sig-"));
  const env = { HOME: h, XDG_CONFIG_HOME: path.join(h, ".config"), ONDORIO_API: "http://127.0.0.1:" + srv.address().port };
  try {
    signed = false;
    assert.equal((await run(["preflight", "bugfix"], env)).code, 0, "a server that never signed is accepted");
    signed = true;
    assert.equal((await run(["preflight", "bugfix"], env)).code, 0);
    const current = ts;
    ts -= 2 * 3600;
    const old = await run(["preflight", "bugfix"], env);
    assert.equal(old.code, 1, "a validly signed but old answer is refused");
    assert.match(old.err, /more than an hour ago/);
    ts = current;
    signed = false;
    const r = await run(["preflight", "bugfix"], env);
    assert.equal(r.code, 1);
    assert.match(r.err, /not signed/);
  } finally { srv.close(); }
});
