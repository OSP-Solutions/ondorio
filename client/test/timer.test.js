import { test } from "node:test";
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import fs from "node:fs";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const CLI = path.join(path.dirname(fileURLToPath(import.meta.url)), "..", "ondorio.js");
const run = (args, cwd, env, input) => new Promise((resolve) => {
  const p = spawn("node", [CLI, ...args], { cwd, env: { ...process.env, ONDORIO_KEY: "", ONDORIO_SCOPE: "", ONDORIO_MODE: "", ONDORIO_NO_USAGE: "", CLAUDE_CODE_SESSION_ID: "", ...env } });
  let o = "", e = ""; p.stdout.on("data", (c) => (o += c)); p.stderr.on("data", (c) => (e += c));
  p.stdin.end(input || "");
  p.on("close", (code) => { assert.equal(code, 0, e); resolve(o); });
});

async function setup() {
  const h = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), "od-timer-")));
  const cards = [];
  const srv = http.createServer((req, res) => {
    let b = ""; req.on("data", (c) => (b += c)); req.on("end", () => {
      if (req.url === "/v1/receipts") cards.push(JSON.parse(b));
      res.writeHead(201, { "content-type": "application/json" });
      res.end(JSON.stringify({ receipt_id: "rc_" + cards.length }));
    });
  });
  await new Promise((r) => srv.listen(0, "127.0.0.1", r));
  const env = { HOME: h, XDG_CONFIG_HOME: path.join(h, ".config"), ONDORIO_API: "http://127.0.0.1:" + srv.address().port };
  const timers = path.join(h, ".config", "ondorio", "last-preflight.json");
  // moves a session's preflight into the past, so durations are told apart without waiting
  const age = (key, secs) => { const t = JSON.parse(fs.readFileSync(timers, "utf8")); t[key] -= secs; fs.writeFileSync(timers, JSON.stringify(t)); };
  const logs = path.join(h, ".claude", "projects", h.replace(/[^a-zA-Z0-9]/g, "-"));
  const log = (name, out) => {
    fs.mkdirSync(logs, { recursive: true });
    fs.writeFileSync(path.join(logs, name + ".jsonl"), JSON.stringify({ type: "assistant", timestamp: new Date(Date.now() + 1000).toISOString(), message: { id: name, usage: { input_tokens: 1, output_tokens: out } } }) + "\n");
  };
  const receipt = async (session) => { await run(["receipt"], h, { ...env, CLAUDE_CODE_SESSION_ID: session }, JSON.stringify({ variant: "normal", task_type: "writing", model: "m", harness: "h", self_outcome: "success" })); return cards.at(-1); };
  const preflight = (session) => run(["preflight", "writing"], h, { ...env, CLAUDE_CODE_SESSION_ID: session });
  return { srv, age, log, receipt, preflight };
}

test("parallel sessions in one folder keep their own timer and token counts", async () => {
  const { srv, age, log, receipt, preflight } = await setup();
  try {
    await preflight("aaaa"); age("aaaa", 600);
    await preflight("bbbb"); age("bbbb", 60);
    log("aaaa", 11); log("bbbb", 22); // bbbb's log is the newest one

    const a = await receipt("aaaa");
    assert.ok(a.duration_s >= 600 && a.duration_s < 660, "A's own start: " + a.duration_s);
    assert.equal(a.tokens.out, 11);
    const b = await receipt("bbbb");
    assert.ok(b.duration_s >= 60 && b.duration_s < 120, "B's timer survived A's receipt: " + b.duration_s);
    assert.equal(b.tokens.out, 22);
  } finally { srv.close(); }
});

test("without a session id, two active logs in a folder give no token count", async () => {
  const { srv, log, receipt, preflight } = await setup();
  try {
    await preflight("");
    log("one", 11); log("two", 22);
    assert.equal((await receipt("")).tokens, undefined);
  } finally { srv.close(); }
});
