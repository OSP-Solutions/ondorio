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
  const api = { status: 201 };
  const srv = http.createServer((req, res) => {
    let b = ""; req.on("data", (c) => (b += c)); req.on("end", () => {
      if (req.url === "/v1/receipts") cards.push(JSON.parse(b));
      res.writeHead(api.status, { "content-type": "application/json" });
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
  return { srv, api, h, env, cards, logs, age, log, receipt, preflight };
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

test("a rejected card keeps the timer for the corrected one", async () => {
  const { srv, api, h, env, cards, age, log, receipt, preflight } = await setup();
  try {
    await preflight("aaaa"); age("aaaa", 600); log("aaaa", 11);
    api.status = 400;
    const p = spawn("node", [CLI, "receipt"], { cwd: h, env: { ...process.env, ONDORIO_KEY: "", ONDORIO_NO_USAGE: "", ...env, CLAUDE_CODE_SESSION_ID: "aaaa" }, stdio: ["pipe", "ignore", "ignore"] });
    p.stdin.end(JSON.stringify({ variant: "normal", task_type: "writing", model: "m", harness: "h", self_outcome: "success" }));
    assert.equal(await new Promise((r) => p.on("close", r)), 1);
    assert.ok(cards.at(-1).duration_s >= 600);
    api.status = 201;
    const again = await receipt("aaaa");
    assert.ok(again.duration_s >= 600, "duration: " + again.duration_s);
    assert.equal(again.tokens.out, 11);
    assert.equal((await receipt("aaaa")).duration_s, undefined, "used up once a card went through");
  } finally { srv.close(); }
});

test("the model and version in the session log are sent next to the declared model, never over it", async () => {
  const { srv, h, env, cards, logs, preflight } = await setup();
  try {
    const send = async (harness, extra) => {
      await preflight("aaaa");
      fs.mkdirSync(logs, { recursive: true });
      fs.writeFileSync(path.join(logs, "aaaa.jsonl"), JSON.stringify({ type: "assistant", version: "2.1.3", timestamp: new Date(Date.now() + 1000).toISOString(), message: { id: "x", model: "claude-seen-1", usage: { input_tokens: 1, output_tokens: 2 } } }) + "\n");
      const card = { variant: "normal", task_type: "writing", model: "declared", harness, self_outcome: "success", observed_model: "typed-in", ...extra };
      await run(["receipt"], h, { ...env, CLAUDE_CODE_SESSION_ID: "aaaa" }, JSON.stringify(card));
      return cards.at(-1);
    };
    const c = await send("claude-code", { tokens: { in: 5, out: 5 } });
    assert.deepEqual([c.model, c.observed_model, c.harness_version, c.tokens], ["declared", "claude-seen-1", "2.1.3", { in: 5, out: 5 }]);
    const other = await send("cursor");
    assert.deepEqual([other.observed_model, other.harness_version], [undefined, undefined]);
  } finally { srv.close(); }
});
