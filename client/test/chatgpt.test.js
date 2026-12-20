import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { scanChatgpt, buildCard, summarize, renderReport } from "../import.js";

const NOW = Date.UTC(2026, 11, 20, 12);
const conv = (id, t0, text, model = "gpt-5-5", over = {}) => ({
  conversation_id: id, create_time: t0 / 1000, update_time: (t0 + 600000) / 1000,
  mapping: {
    a: { id: "a", message: { author: { role: "user" }, create_time: t0 / 1000, content: { content_type: "text", parts: [text] }, metadata: {} } },
    b: { id: "b", message: { author: { role: "assistant" }, create_time: (t0 + 60000) / 1000, content: { parts: ["reply with TOPSECRET detail"] }, metadata: { model_slug: model } } },
  }, ...over,
});
const day = 86400000;
const sample = () => [
  conv("c1", NOW - 5 * day, "write a blog post about TOPSECRET project Acme (john@acme.com)"),
  conv("c2", NOW - 6 * day, "hello there my friend", "gpt-4o"),
  conv("old", NOW - 500 * day, "write an essay"),
  conv("nomodel", NOW - 7 * day, "write an essay", undefined, { default_model_slug: null, mapping: { a: conv("x", NOW).mapping.a } }),
  conv("live", NOW - 60000, "write an email now"),
];
function dirWith(list) {
  const d = fs.mkdtempSync(path.join(os.tmpdir(), "ondorio-cg-"));
  fs.writeFileSync(path.join(d, "conversations-000.json"), JSON.stringify(list.slice(0, 3)));
  fs.writeFileSync(path.join(d, "conversations-001.json"), JSON.stringify(list.slice(3)));
  fs.writeFileSync(path.join(d, "user.json"), "{}");
  return d;
}

test("ChatGPT export: parsed locally, filtered, no content in cards or report", () => {
  const { sessions, skipped } = scanChatgpt(dirWith(sample()), { now: NOW });
  assert.equal(sessions.length, 2);
  assert.deepEqual(sessions.map((s) => s.model).sort(), ["gpt-4o", "gpt-5-5"]);
  assert.equal(skipped["older than 400 days (the server's limit)"], 1);
  assert.equal(skipped["no model or prompt"], 1);
  assert.equal(skipped["still active (last 3h)"], 1);
  const blog = sessions.find((s) => s.model === "gpt-5-5");
  assert.equal(blog.task, "writing");
  assert.equal(blog.prompt, undefined);
  const card = buildCard(blog, "salt");
  assert.equal(card.harness, "chatgpt"); assert.equal(card.variant, "normal");
  assert.deepEqual(card.measured, ["duration"]); // no token counts in the export, so none are claimed as measured
  const wire = JSON.stringify(card) + renderReport(summarize(sessions), skipped) + JSON.stringify(sessions);
  assert.ok(!/TOPSECRET|Acme|john@/.test(wire), "no conversation content may appear");
});

test("ChatGPT export: reads a zip and a single json without extra tools", (t) => {
  const d = dirWith(sample());
  const zip = path.join(d, "export.zip");
  try { execFileSync("zip", ["-q", "-j", zip, path.join(d, "conversations-000.json"), path.join(d, "conversations-001.json"), path.join(d, "user.json")]); }
  catch { t.skip("zip command not available"); return; }
  assert.equal(scanChatgpt(zip, { now: NOW }).sessions.length, 2);
  assert.equal(scanChatgpt(path.join(d, "conversations-000.json"), { now: NOW }).sessions.length, 2);
  assert.match(scanChatgpt(path.join(d, "nope.zip")).error, /cannot read/);
});
