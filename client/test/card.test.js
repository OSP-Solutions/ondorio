import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import fs from "node:fs";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { NEW_CARD_FIELDS, NEW_OUTCOME_FIELDS, changedLater, survivalEvidence } from "../import.js";

// The optional card and outcome fields: what is said about how a figure was measured, and why one is missing.

const CLI = path.join(path.dirname(fileURLToPath(import.meta.url)), "..", "ondorio.js");
const DAY = 86400, ago = (days) => new Date(Date.now() - days * DAY * 1000).toISOString();

async function setup() {
  const h = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), "od-card-")));
  const repo = path.join(h, "repo"), bin = path.join(h, "bin"), only = path.join(h, "only"), config = path.join(h, ".config", "ondorio");
  for (const d of [repo, bin, only]) fs.mkdirSync(d);
  const tool = (name, body) => fs.writeFileSync(path.join(bin, name), `#!/usr/bin/env node\nconst fs = require("fs"); let g; try { g = JSON.parse(fs.readFileSync(${JSON.stringify(path.join(h, name + ".json"))})); } catch { process.exit(1); }\n` +
    `if (g.exit) { process.stderr.write(g.stderr || ""); process.exit(g.exit); }\nconst a = process.argv.slice(2);\n${body}\n`, { mode: 0o755 });
  tool("gh", `const [cmd, at = ""] = a;
const api = () => at === "repos/{owner}/{repo}" ? { default_branch: "main" } : at.includes("/rules/") ? [] : at.includes("/branches/") ? g.branch || { name: "main" }
  : at.includes("/check-runs") ? { check_runs: g.checks || [] } : { statuses: [] };
console.log(JSON.stringify(cmd === "run" ? g.runs || [] : cmd === "api" ? api() : g.prs || []));`);
  tool("glab", `console.log(JSON.stringify(a[1].includes("/pipelines?") ? g.pipelines || [] : g.merges || []));`);
  // a PATH with git and node only, for "gh is not installed"
  for (const t of ["git", "node"]) fs.symlinkSync(execFileSync("sh", ["-c", "command -v " + t], { encoding: "utf8" }).trim(), path.join(only, t));
  const git = (args, date, cwd = repo) => execFileSync("git", ["-c", "user.name=t", "-c", "user.email=t@example.test", ...args], { cwd, encoding: "utf8", stdio: ["ignore", "pipe", "ignore"], env: { ...process.env, ...(date ? { GIT_AUTHOR_DATE: date, GIT_COMMITTER_DATE: date } : {}) } }).trim();
  const write = (file, text = "x\n") => { fs.mkdirSync(path.dirname(path.join(repo, file)), { recursive: true }); fs.writeFileSync(path.join(repo, file), text); };
  const commit = (file, daysAgo = 0, text, msg = file) => { if (file) write(file, text); git(["add", "-A"]); git(["commit", "-q", "-m", msg], ago(daysAgo)); return git(["rev-parse", "HEAD"]); };
  git(["init", "-q", "-b", "main"]);
  git(["config", "user.email", "t@example.test"]); git(["config", "user.name", "t"]);

  const seen = { receipts: [], outcomes: [], urls: [], old: false, status: 201, runs: 0, extra: {} };
  const srv = http.createServer((req, res) => {
    let b = ""; req.on("data", (c) => (b += c)); req.on("end", () => {
      seen.urls.push(req.url);
      const body = b ? JSON.parse(b) : undefined;
      const send = (code, j) => { res.writeHead(code, { "content-type": "application/json" }); res.end(JSON.stringify(j)); };
      if (req.url.startsWith("/v1/preflight")) return send(200, { confidence: "none", run_id: "run_" + String(++seen.runs).padStart(16, "a") });
      if (req.url === "/v1/classify") return send(200, { task_type: "bugfix", confidence: "medium", alternatives: [{ task_type: "refactor", score: 1 }, { variant: "code" }], classify_version: "lex-3" });
      if (req.url === "/v1/receipts") {
        seen.receipts.push(body);
        const unknown = seen.old && Object.keys(body).find((k) => NEW_CARD_FIELDS.includes(k));
        if (unknown) return send(400, { error: `invalid JSON: unknown field "${unknown}"` });
        return send(seen.status, seen.status < 300 ? { receipt_id: "rc_" + seen.receipts.length, receipt_token: "ort_t", ...(body.reference ? { reference: body.reference } : {}), ...seen.extra } : { error: "no" });
      }
      seen.outcomes.push(body);
      if (seen.old && !["committed", "ci_passed", "pr_merged", "survived_7d", "rewritten"].some((k) => k in body)) return send(400, { error: "at least one signal required" });
      if (seen.old && Object.keys(body).some((k) => NEW_OUTCOME_FIELDS.includes(k))) return send(400, { error: 'invalid JSON: unknown field "match"' });
      send(201, { ok: true });
    });
  });
  await new Promise((r) => srv.listen(0, "127.0.0.1", r));
  const env = { ...process.env, HOME: h, XDG_CONFIG_HOME: path.join(h, ".config"), PATH: bin + path.delimiter + process.env.PATH, ONDORIO_API: "http://127.0.0.1:" + srv.address().port,
    ONDORIO_KEY: "", ONDORIO_SCOPE: "", ONDORIO_MODE: "", ONDORIO_NO_USAGE: "", ONDORIO_REPO_SALT: "", CLAUDE_CODE_SESSION_ID: "", CODEX_THREAD_ID: "", CODEX_HOME: "" };
  const run = (args, input = "", extra = {}, cwd = repo) => new Promise((resolve) => {
    const p = spawn(process.execPath, [CLI, ...args], { cwd, env: { ...env, ...extra } });
    let o = "", e = ""; p.stdout.on("data", (c) => (o += c)); p.stderr.on("data", (c) => (e += c));
    p.stdin.end(input);
    p.on("close", (code) => resolve({ code, out: o, err: e }));
  });
  const json = async (...a) => { const r = await run(...a); assert.equal(r.code, 0, r.err); return JSON.parse(r.out); };
  const receipt = async (card = {}, extra, cwd) => {
    const r = await json(["receipt"], JSON.stringify({ task_type: "feature", model: "m", harness: "h", self_outcome: "success", ...card }), extra, cwd);
    return { ...r, card: seen.receipts.at(-1) };
  };
  const preflight = (task = "feature", extra, cwd) => json(["preflight", task], "", extra, cwd);
  const settle = (extra) => json(["settle"], "", extra);
  const file = path.join(repo, ".git", "ondorio", "pending.json");
  const pending = () => JSON.parse(fs.readFileSync(file, "utf8"));
  const age = (days) => fs.writeFileSync(file, JSON.stringify(pending().map((e) => ({ ...e, ts: Math.floor(Date.now() / 1000) - days * DAY, ghAt: 0 }))));
  const sent = () => seen.outcomes.splice(0).map(({ receipt_id, source, receipt_token, ...s }) => s);
  const merged = () => Object.assign({}, ...sent());
  const answer = (name, j) => fs.writeFileSync(path.join(h, name + ".json"), JSON.stringify(j));
  return { h, repo, config, only, git, write, commit, run, json, receipt, preflight, settle, pending, age, sent, merged, answer, seen, env, close: () => srv.close() };
}
const withRepo = (name, fn) => test(name, async () => { const t = await setup(); try { await fn(t); } finally { t.close(); } });

withRepo("a card says who set the size, what test files exist, and why duration and tokens are missing", async (t) => {
  t.commit("base.js", 39);
  t.write("app.test.js"); t.write("w.js");
  const { card } = await t.receipt({ client_version: "typed", label_source: "classify", lost_since_last: 9 });
  assert.match(card.client_version, /^\d+\.\d+\.\d+$/);
  assert.equal(card.size_source, "git");
  assert.deepEqual([card.test_evidence, card.tests_touched, card.test_rule], ["files_present", true, "names-1"]);
  assert.deepEqual([card.duration_missing, card.tokens_missing], ["no_preflight", "no_preflight"]);
  assert.deepEqual([card.label_source, card.lost_since_last, card.preflight_used, card.run_id], [undefined, undefined, undefined, undefined]);
  assert.equal((await t.receipt({ size: "L" })).card.size_source, "agent");
  assert.equal((await t.receipt({}, { ONDORIO_NO_USAGE: "1" })).card.tokens_missing, "disabled");
  await t.preflight();
  const timers = path.join(t.config, "last-preflight.json");
  fs.writeFileSync(timers, JSON.stringify(Object.fromEntries(Object.entries(JSON.parse(fs.readFileSync(timers, "utf8"))).map(([k, v]) => [k, v - 7 * 3600]))));
  fs.rmSync(path.join(t.config, "preflight-state.json"));
  assert.equal((await t.receipt()).card.duration_missing, "too_old");
  await t.preflight();
  const fresh = (await t.receipt()).card;
  assert.deepEqual([fresh.preflight_used, fresh.tokens_missing, fresh.duration_missing], [true, "no_log", undefined]);
  assert.match(fresh.run_id, /^run_/);
});

withRepo("caller fields are sent only in their expected shape, and never anything that looks like a commit id", async (t) => {
  const sha = t.commit("base.js", 39);
  const bad = await t.receipt({ reference: sha.slice(0, 12), derived_source: "x", abort_reason: "it broke in src/a.js", approvals_by: { permission: 1, "src/a.js": 2 }, permission_granted: "yesterday" });
  assert.deepEqual(bad.dropped_tags.not_sent.sort(), ["abort_reason", "approvals_by", "derived_source", "permission_granted", "reference"]);
  assert.ok(!JSON.stringify(bad.card).includes(sha.slice(0, 12)));
  assert.ok(!JSON.stringify(bad.card).includes("src/a.js"));
  const good = { reference: "JIRA-1234", derived_from: "docs", derived_source: "docs:go-blog", model_chosen_by: "user", abort_reason: "blocked", human_stops: 1, approvals_by: { correction: 2 }, permission_scope: "ask", permission_granted: "2026-12-01", remainder_named: true, acceptance_changed: false, replay: "not_replayed" };
  const r = await t.receipt(good);
  assert.equal(r.reference, "JIRA-1234");
  for (const [k, v] of Object.entries(good)) assert.deepEqual(r.card[k], v, k);
});

withRepo("a preview shows the card and sends, saves and uses up nothing", async (t) => {
  t.commit("base.js", 39);
  await t.preflight();
  t.write("w.js");
  const p = await t.json(["receipt", "--preview"], JSON.stringify({ task_type: "feature", model: "m", harness: "h", self_outcome: "success" }));
  assert.equal(p.preview, true);
  assert.deepEqual([p.card.size_source, p.card.preflight_used], ["git", true]);
  assert.equal(t.seen.receipts.length, 0);
  assert.equal((await t.receipt()).card.run_id, p.card.run_id);
});

withRepo("two open tasks keep their own preflight, by run_id or by task type", async (t) => {
  t.commit("base.js", 39);
  await t.preflight("bugfix"); await t.preflight("feature");
  const a = (await t.receipt({ task_type: "bugfix" })).card;
  assert.equal(a.run_id, "run_aaaaaaaaaaaaaaa1");
  const b = (await t.receipt({ task_type: "feature" })).card;
  assert.equal(b.run_id, "run_aaaaaaaaaaaaaaa2", "the later preflight's timer survived the earlier task's receipt");
  await t.preflight("feature"); await t.preflight("feature");
  assert.equal((await t.receipt({ run_id: "run_aaaaaaaaaaaaaaa3" })).card.run_id, "run_aaaaaaaaaaaaaaa3");
  assert.equal((await t.receipt()).card.run_id, "run_aaaaaaaaaaaaaaa4");
  assert.equal((await t.receipt()).card.preflight_used, undefined, "both are used up");
});

withRepo("cache writes and the counted scope are read from a Claude Code log, and a Codex log gives the difference since the preflight", async (t) => {
  t.commit("base.js", 39);
  const dir = path.join(t.h, ".claude", "projects", t.repo.replace(/[^a-zA-Z0-9]/g, "-"));
  const env = { CLAUDE_CODE_SESSION_ID: "s1" };
  await t.preflight("feature", env);
  const line = (id, u) => JSON.stringify({ type: "assistant", timestamp: new Date(Date.now() + 1000).toISOString(), message: { id, model: "claude-x", usage: u } }) + "\n";
  fs.mkdirSync(path.join(dir, "s1", "subagents"), { recursive: true });
  fs.writeFileSync(path.join(dir, "s1.jsonl"), line("a", { input_tokens: 10, cache_creation_input_tokens: 7, cache_read_input_tokens: 3, output_tokens: 5 }));
  fs.writeFileSync(path.join(dir, "s1", "subagents", "agent-1.jsonl"), line("b", { input_tokens: 1, cache_creation_input_tokens: 2, output_tokens: 1 }));
  assert.deepEqual((await t.receipt({ harness: "claude-code" }, env)).card.tokens, { in: 20, out: 6, cached: 3, cache_write: 9, scope: "session_subagents" });

  await t.preflight();
  const day = path.join(t.h, ".codex", "sessions", "2026", "12", "26"); fs.mkdirSync(day, { recursive: true });
  const at = (s) => new Date(Date.now() + s * 1000).toISOString();
  const usage = (s, i, c, o) => JSON.stringify({ timestamp: at(s), type: "event_msg", payload: { type: "token_count", info: { total_token_usage: { input_tokens: i, cached_input_tokens: c, output_tokens: o } } } });
  fs.writeFileSync(path.join(day, "rollout-1.jsonl"), [
    JSON.stringify({ timestamp: at(-600), type: "session_meta", payload: { id: "abc", cwd: t.repo, cli_version: "0.9.0" } }),
    usage(-300, 1000, 400, 500),
    JSON.stringify({ timestamp: at(1), type: "turn_context", payload: { model: "gpt-5.5" } }),
    usage(2, 1600, 700, 800),
  ].join("\n") + "\n");
  const c = (await t.receipt({ harness: "codex" })).card;
  assert.deepEqual([c.tokens, c.observed_model, c.harness_version], [{ in: 300, out: 300, cached: 300, cache_write: 0, scope: "session" }, "gpt-5.5", "0.9.0"]);
});

withRepo("a receipt says whether its task type came from classify, and preflight 'other' outside a repository is normal mode", async (t) => {
  t.commit("base.js", 39);
  await t.json(["classify", "fix the crash in the parser"]);
  const c = (await t.receipt({ task_type: "bugfix" })).card;
  assert.deepEqual([c.label_source, c.classify_confidence, c.classify_runner_up, c.classify_version], ["classify", "medium", "refactor", "lex-3"]);
  assert.ok(!JSON.stringify(c).includes("parser"));
  assert.equal((await t.receipt({ task_type: "bugfix" })).card.label_source, undefined, "used once");
  await t.json(["classify", "fix the crash in the parser"]);
  const d = (await t.receipt({ task_type: "docs" })).card;
  assert.deepEqual([d.label_source, d.classify_confidence], ["agent", undefined]);
  await t.preflight("other", {}, t.h);
  assert.match(t.seen.urls.at(-1), /variant=normal/);
  await t.preflight("other");
  assert.match(t.seen.urls.at(-1), /variant=code/);
});

withRepo("an older server gets the card and the outcome again without the fields it does not know", async (t) => {
  t.commit("base.js", 39); t.write("w.js");
  t.seen.old = true;
  const r = await t.receipt();
  assert.equal(r.receipt_id, "rc_2");
  assert.ok(!NEW_CARD_FIELDS.some((k) => k in r.card));
  t.commit("w.js"); t.age(2); t.answer("gh", { runs: [] });
  const s = await t.settle();
  assert.deepEqual(t.sent().filter((x) => !Object.keys(x).some((k) => NEW_OUTCOME_FIELDS.includes(k))), [{ committed: true }]);
  assert.equal(s.settled, 1);
  await t.settle();
  assert.deepEqual(t.sent(), [], "a status it cannot take is not tried again");
});

withRepo("lost and declined cards are counted locally and go out only with the next card", async (t) => {
  t.commit("base.js", 39);
  fs.mkdirSync(t.config, { recursive: true });
  fs.writeFileSync(path.join(t.config, "unsent.json"), JSON.stringify([{ local: "q_1", ts: 0, card: { variant: "normal", task_type: "writing", model: "m" }, reported: {} }]));
  await t.settle();
  await t.json(["status"]).then((s) => assert.deepEqual([s.dropped[0].task_type, s.dropped[0].why], ["writing", "older than 30 days"]));
  await t.run(["decline"]); await t.run(["decline"]);
  assert.equal(t.seen.receipts.length, 0, "declining sends nothing");
  t.seen.status = 500;
  const q = await t.receipt({ variant: "normal", task_type: "writing" });
  assert.equal(q.queued, true);
  t.seen.status = 201;
  await t.settle();
  assert.deepEqual([t.seen.receipts.at(-1).lost_since_last, t.seen.receipts.at(-1).declined_since_last], [1, 2]);
  const next = (await t.receipt({ variant: "normal", task_type: "writing" })).card;
  assert.deepEqual([next.lost_since_last, next.declined_since_last], [undefined, undefined]);
});

withRepo("saying no to an import preview sends nothing, and is counted once however often", async (t) => {
  const dir = path.join(t.h, ".claude", "projects", "-notes"); fs.mkdirSync(dir, { recursive: true });
  const when = (s) => new Date(Date.now() - 2 * DAY * 1000 + s * 1000).toISOString();
  fs.writeFileSync(path.join(dir, "s.jsonl"), [
    JSON.stringify({ type: "user", timestamp: when(0), cwd: t.h, message: { content: "write a poem about rain" } }),
    JSON.stringify({ type: "assistant", timestamp: when(60), message: { id: "a", model: "claude-x", usage: { input_tokens: 1, output_tokens: 2 } } }),
  ].join("\n") + "\n");
  for (let i = 0; i < 2; i++) assert.match((await t.run(["import", "--contribute"], "n\n")).err, /Nothing sent\. The number of cards you declined \(1\)/);
  assert.equal(t.seen.urls.length, 0);
  assert.equal((await t.receipt({ variant: "normal", task_type: "writing" })).card.declined_since_last, 1);
});

withRepo("files marked linguist-generated do not count toward size", async (t) => {
  t.commit(".gitattributes", 39, "gen/** linguist-generated=true\n");
  t.write("gen/api.ts", "x\n".repeat(900)); t.write("w.js");
  const { scope } = (await t.receipt()).card;
  assert.deepEqual([scope.files, scope.loc], ["1", "1-19"]);
});

withRepo("why there is no CI result is reported when it changes, and at the end of the window", async (t) => {
  t.commit("base.js", 39); t.write("w.js"); await t.receipt(); t.commit("w.js"); t.age(2);
  t.answer("gh", { runs: [] });
  await t.settle();
  assert.deepEqual(t.sent(), [{ committed: true, match: "file_overlap", match_share: 1 }, { ci_status: "no_runs", checks_required: 0 }]);
  await t.settle();
  assert.deepEqual(t.sent(), [], "said once");
  t.answer("gh", { runs: [{ status: "completed", conclusion: "cancelled" }] });
  t.age(2); await t.settle();
  assert.equal(t.merged().ci_status, "cancelled");
  t.answer("gh", { exit: 4, stderr: "To get started with GitHub CLI, please run: gh auth login" });
  t.age(2); await t.settle();
  assert.deepEqual(t.merged(), { ci_status: "unavailable", ci_reason: "not_authenticated", checks_required: 0 });
  t.age(2); await t.settle({ PATH: t.only });
  assert.equal(t.merged().ci_reason, "no_gh");
  t.answer("gh", { runs: [{ status: "in_progress" }] });
  t.age(2); await t.settle();
  assert.equal(t.merged().ci_status, "pending");
  t.age(31); await t.settle();
  const last = t.merged();
  assert.deepEqual([last.ci_status, last.ci_reason, last.closed_reason, last.survival_method], ["unavailable", "window_closed", "window_closed", undefined]);
  assert.equal((await t.json(["status"])).closed.at(-1).reason, "window_closed");
});

withRepo("a required check that did not run is named as such", async (t) => {
  t.commit("base.js", 39); t.write("w.js");
  t.answer("gh", { branch: { protection: { required_status_checks: { contexts: ["build"] } } } });
  t.git(["remote", "add", "origin", "https://github.example/a/b.git"]);
  await t.receipt(); t.commit("w.js"); t.age(2);
  await t.settle();
  assert.deepEqual(t.sent().at(-1), { ci_status: "unavailable", ci_reason: "required_missing", checks_required: 1 });
});

withRepo("GitLab results come from glab; without it, and on other hosts, they are unknown", async (t) => {
  t.commit("base.js", 39);
  t.git(["remote", "add", "origin", "git@gitlab.example:a/b.git"]);
  t.write("w.js"); await t.receipt(); t.commit("w.js"); t.age(2);
  t.answer("glab", { pipelines: [{ id: 1, ref: "main", status: "failed" }, { id: 2, ref: "main", status: "success" }], merges: [{ state: "merged" }] });
  await t.settle();
  assert.deepEqual(t.sent().at(-1), { ci_passed: true, ci_status: "passed", pr_merged: true });
  t.write("v.js"); await t.receipt(); t.commit("v.js"); t.age(2);
  await t.settle({ PATH: t.only });
  assert.deepEqual([t.merged().ci_reason], ["not_github"]);
  t.git(["remote", "set-url", "origin", "https://bitbucket.org/a/b.git"]);
  t.write("u.js"); await t.receipt(); t.commit("u.js"); t.age(2);
  t.answer("gh", { runs: [{ status: "completed", conclusion: "success" }] });
  await t.settle();
  const s = t.merged();
  assert.deepEqual([s.ci_passed, s.ci_reason], [undefined, "not_github"]);
});

withRepo("how a commit was tied to the task: seen at receipt time, or by a trailer the commit already has", async (t) => {
  t.commit("base.js", 39);
  await t.preflight();
  t.commit("w.js"); await t.receipt(); await t.settle();
  assert.deepEqual(t.sent()[0], { committed: true, match: "exact_commit" });
  t.write("a.js"); await t.receipt({ reference: "TASK-77" });
  // the commit holds none of the files seen at receipt time: only the trailer ties it
  fs.rmSync(path.join(t.repo, "a.js")); t.write("b.js"); t.commit(null, 0, "", "rewritten elsewhere\n\nRefs: TASK-77");
  await t.settle();
  assert.ok(t.sent().some((s) => s.committed === true && s.match === "trailer"));
});

withRepo("survival says how it was measured, how busy the repository was, and whether the work changed later", async (t) => {
  t.commit("base.js", 60);
  const ten = Array.from({ length: 10 }, (_, i) => `const value${i} = ${i};`).join("\n") + "\n";
  const sha = t.commit("a.js", 40, ten);
  t.commit("other.js", 36);
  assert.deepEqual(survivalEvidence(t.repo, [sha]), { survived_7d: true, survival_method: "blame", lines_gone_7d: 0, rewritten: 0, repo_commits_in_window: 1 });
  assert.equal(changedLater(t.repo, [sha]), false);
  t.commit("a.js", 2, ten.split("\n").slice(0, 5).join("\n") + "\n");
  assert.equal(changedLater(t.repo, [sha]), true);
  assert.equal(survivalEvidence(t.repo, [sha]).survived_7d, true, "and it is not a failure");
});

withRepo("a block cut into another file is unknown, not lost; a revert is named", async (t) => {
  t.commit("lib.js", 60, "// shared\n");
  const ten = Array.from({ length: 10 }, (_, i) => `const value${i} = ${i};`).join("\n") + "\n";
  const sha = t.commit("lib.js", 40, "// shared\n" + ten);
  t.write("lib.js", "// shared\n"); t.write("moved.js", ten); t.commit(null, 38, "", "move");
  assert.deepEqual(survivalEvidence(t.repo, [sha]), {});
  const other = t.commit("c.js", 30, ten.replace(/value/g, "other"));
  execFileSync("git", ["-C", t.repo, "revert", "--no-edit", other], { stdio: "ignore", env: { ...process.env, GIT_AUTHOR_DATE: ago(29), GIT_COMMITTER_DATE: ago(29) } });
  const ev = survivalEvidence(t.repo, [other]);
  assert.deepEqual([ev.survived_7d, ev.survival_method, ev.lines_gone_7d], [false, "revert_message", 1]);
});

withRepo("an entry closes with a reason, and intact work is looked at once more at day thirty", async (t) => {
  t.commit("base.js", 60);
  t.write("w.js", "const answer = 42;\n"); await t.receipt(); const sha = t.commit("w.js", 20);
  fs.writeFileSync(path.join(t.repo, ".git", "ondorio", "pending.json"), JSON.stringify(t.pending().map((e) => ({ ...e, sha, ts: Math.floor(Date.now() / 1000) - 21 * DAY }))));
  t.answer("gh", { runs: [{ status: "completed", conclusion: "success" }], prs: [{ number: 1 }] });
  assert.equal((await t.settle()).pending, 0);
  assert.equal(t.sent().at(-1).closed_reason, "complete");
  assert.equal(t.pending()[0].recheck, true);
  t.commit("w.js", 1, "const answer = 43;\n");
  t.age(31); await t.settle();
  assert.deepEqual(t.sent(), [{ changed_later: true }]);
  assert.deepEqual(t.pending(), []);
});
