import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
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
  assert.equal(j.sessions, 1);
  assert.equal(j.code, 1);
  assert.equal(j.by_task[0].key, "bugfix");
  assert.equal(j.by_task[0].committed, 1);
  assert.ok(!/TOPSECRET|secret-project/.test(out));
});

test("--exclude drops a project", () => {
  const home = fixture();
  const out = execFileSync("node", [CLI, "import", "--json", "--exclude=secret-project"], { env: { ...process.env, HOME: home, XDG_CONFIG_HOME: path.join(home, ".config") }, encoding: "utf8" });
  assert.equal(JSON.parse(out).sessions, 0);
});

test("cards contain only enums, numbers and a hash", () => {
  const s = { variant: "code", task: "bugfix", model: "m", tok: { in: 1, out: 20000, cached: 0 }, active: 120, start: Date.now() - 864e5 * 5, git: { commits: 1, remote: "git@h:secret/repo.git", scope: { files: "1", loc: "1-19" } } };
  const c = buildCard(s, "salt");
  assert.equal(c.self_outcome, "success");
  assert.match(c.repo_hash, /^[0-9a-f]{32}$/);
  assert.ok(!JSON.stringify(c).includes("secret"));
  assert.equal(buildCard({ ...s, variant: "normal" }, "salt"), null);
});
