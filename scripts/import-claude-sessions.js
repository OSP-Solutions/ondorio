#!/usr/bin/env node
// Import past Claude Code sessions into Ondorio as anonymous task cards.
//
// Everything runs on this machine. For each session log in ~/.claude/projects it reads only: timestamps, the model name,
// token usage numbers, the working directory (to ask git what landed) and the FIRST prompt, which is classified by a LOCAL
// Ondorio server (localhost only) and then discarded. What is sent to Ondorio is an enum/number card: task type, subtype,
// stack tokens, size, file/line buckets, model, harness, tokens, active duration, the session start time, and a salted hash
// of the git remote. Never prompts, paths, repo names, branch names, commit messages or code.
//
// Default is a DRY RUN: it writes a preview you can read (~/.config/ondorio/import-preview.jsonl) and sends nothing.
//   node scripts/import-claude-sessions.js                       # dry run, all projects
//   node scripts/import-claude-sessions.js --push                # send, paced under the server's import budget (300/hour)
// Options: --base URL (default https://ondorio.com)  --classify-base URL (localhost only, default http://localhost:8080)
//          --per-hour N (default 300, the server's import budget per hour)  --limit N  --since YYYY-MM-DD  --state FILE
"use strict";
const fs = require("fs"), os = require("os"), path = require("path"), readline = require("readline");
const { execFileSync } = require("child_process");
const { createHmac, randomBytes } = require("crypto");

const args = process.argv.slice(2);
const flag = (n, d) => { const i = args.indexOf("--" + n); return i < 0 ? d : (args[i + 1] && !args[i + 1].startsWith("--") ? args[i + 1] : true); };
const PUSH = !!flag("push", false);
const BASE = String(flag("base", "https://ondorio.com")).replace(/\/$/, "");
const CLS = String(flag("classify-base", "http://localhost:8080")).replace(/\/$/, "");
const PER_HOUR = Number(flag("per-hour", 300));
const LIMIT = Number(flag("limit", 0));
const SINCE = flag("since", "") ? Date.parse(flag("since", "")) : 0;
const CFG = path.join(os.homedir(), ".config", "ondorio");
const STATE = String(flag("state", path.join(CFG, "import-state.json")));
const PREVIEW = path.join(CFG, "import-preview.jsonl");
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const readJSON = (p, d) => { try { return JSON.parse(fs.readFileSync(p, "utf8")); } catch { return d; } };
const writeJSON = (p, v, mode) => { fs.mkdirSync(path.dirname(p), { recursive: true }); fs.writeFileSync(p, JSON.stringify(v, null, 2) + "\n", { mode: mode || 0o644 }); };

if (!/^https?:\/\/(localhost|127\.0\.0\.1)(:\d+)?$/.test(CLS)) { console.error("--classify-base must be localhost: prompt text must never leave this machine."); process.exit(2); }

function git(cwd, a) { try { return execFileSync("git", ["-C", cwd, ...a], { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"], timeout: 20000 }).trim(); } catch { return null; } }

// ---- code scope from git (same buckets as the npm client) ----
const bucket = (n, edges, names) => { for (let i = 0; i < edges.length; i++) if (n <= edges[i]) return names[i]; return names[names.length - 1]; };
const FILE_B = ["1", "2-3", "4-10", "11-30", "31+"], LOC_B = ["1-19", "20-99", "100-399", "400-1499", "1500+"];
const LAYERS = [
  ["tests", /(^|\/)(tests?|specs?|__tests__|e2e)\/|\.(test|spec)\.|_test\.|test_[^/]*\.py$/i], ["database", /(^|\/)(migrations?|schema|prisma|sql|db)\/|\.sql$/i],
  ["infra", /dockerfile|docker-compose|\.tf$|(^|\/)(k8s|helm|terraform|ansible|\.github\/workflows|\.circleci)\//i], ["docs", /\.mdx?$|(^|\/)docs?\//i],
  ["mobile", /(^|\/)(ios|android)\/|\.(swift|kt)$/i], ["build", /(^|\/)(package\.json|pnpm-lock|yarn\.lock|go\.(mod|sum)|cargo\.(toml|lock)|makefile|build\.gradle|pom\.xml|tsconfig|vite\.config|webpack)/i],
  ["config", /\.(ya?ml|toml|ini|env|json)$|(^|\/)config\//i], ["frontend", /\.(tsx|jsx|vue|svelte|css|scss|html)$|(^|\/)(components|pages|ui|frontend|web|public|styles?)\//i],
  ["backend", /\.(go|py|rb|java|rs|php|cs|ex|exs|scala|js|ts)$|(^|\/)(api|server|backend|services?|handlers?|controllers?|routes?|cmd|internal)\//i],
];

function gitEvidence(cwd, startMs, endMs) {
  if (!cwd || !fs.existsSync(cwd) || git(cwd, ["rev-parse", "--show-toplevel"]) === null) return null;
  const email = git(cwd, ["config", "user.email"]);
  if (!email) return null; // without an author filter, other people's commits could be mistaken for this session's work
  const since = Math.floor(startMs / 1000) - 60, until = Math.floor(endMs / 1000) + 1800;
  const shas = (git(cwd, ["log", "--all", "--no-merges", `--author=${email}`, `--since=@${since}`, `--until=@${until}`, "--format=%H"]) || "").split("\n").filter(Boolean);
  const remote = git(cwd, ["remote", "get-url", "origin"]);
  if (!shas.length) return { commits: 0, remote };
  const files = new Set(); let loc = 0;
  for (const sha of shas.slice(0, 50)) {
    for (const l of (git(cwd, ["show", "--numstat", "--format=", sha]) || "").split("\n").filter(Boolean)) {
      const [a, d, f] = l.split("\t"); files.add(f); loc += (/^\d+$/.test(a) ? +a : 0) + (/^\d+$/.test(d) ? +d : 0);
    }
  }
  const counts = {};
  for (const f of files) { const h = LAYERS.find(([, re]) => re.test(f)); if (h) counts[h[0]] = (counts[h[0]] || 0) + 1; }
  const layers = Object.entries(counts).sort((a, b) => b[1] - a[1]).slice(0, 5).map(([k]) => k);
  const scope = {};
  if (files.size) { scope.files = bucket(files.size, [1, 3, 10, 30], FILE_B); scope.loc = bucket(loc, [19, 99, 399, 1499], LOC_B); if (layers.length) scope.layers = layers; }
  return { commits: shas.length, scope, remote };
}

// ---- session log parsing ----
function promptText(m) {
  const c = m?.content;
  let t = typeof c === "string" ? c : Array.isArray(c) ? c.filter((x) => x?.type === "text").map((x) => x.text).join("\n") : "";
  if (!t) return "";
  t = t.replace(/<(system-reminder|local-command-[a-z]+|command-[a-z]+|pasted_content[^>]*)>[\s\S]*?<\/\1>/g, " ").replace(/<[^>]{1,80}>/g, " ").replace(/\s+/g, " ").trim();
  return t;
}

async function parseSession(file) {
  const ts = [], byMsg = new Map(), models = {};
  let cwd = "", prompt = "", sid = path.basename(file, ".jsonl"), userMsgs = 0;
  const rl = readline.createInterface({ input: fs.createReadStream(file, { encoding: "utf8" }), crlfDelay: Infinity });
  for await (const line of rl) {
    let o; try { o = JSON.parse(line); } catch { continue; }
    const t = Date.parse(o.timestamp); if (t) ts.push(t);
    if (!cwd && o.cwd) cwd = o.cwd;
    if (o.type === "user" && !o.isSidechain && !o.toolUseResult) {
      const p = promptText(o.message);
      if (p.length >= 8) { userMsgs++; if (!prompt) prompt = p; }
    }
    if (o.type === "assistant" && o.message) {
      const m = o.message;
      if (m.model && !m.model.startsWith("<")) models[m.model] = (models[m.model] || 0) + 1;
      if (m.usage) byMsg.set(m.id || o.uuid, m.usage);
    }
  }
  const tok = { in: 0, out: 0, cached: 0 };
  for (const u of byMsg.values()) { tok.in += (u.input_tokens || 0) + (u.cache_creation_input_tokens || 0); tok.out += u.output_tokens || 0; tok.cached += u.cache_read_input_tokens || 0; }
  ts.sort((a, b) => a - b);
  let active = 0; for (let i = 1; i < ts.length; i++) { const g = (ts[i] - ts[i - 1]) / 1000; if (g <= 600) active += g; }
  const model = Object.entries(models).sort((a, b) => b[1] - a[1])[0]?.[0];
  return { sid, cwd, prompt, userMsgs, model, tok, active: Math.round(active), start: ts[0], end: ts[ts.length - 1] };
}

async function classify(text) {
  let r;
  for (let i = 0; i < 6; i++) { // the server rate-limits classify; back off and retry
    r = await fetch(CLS + "/v1/classify", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ text: text.slice(0, 480) }) });
    if (r.status !== 429) break;
    await sleep(1500 * (i + 1));
  }
  if (!r.ok) throw new Error("classify " + r.status);
  await sleep(700);
  const j = await r.json();
  return j.preflight_params ? j : (j.data || j);
}

const sizeFromTokens = (out) => (out < 15000 ? "S" : out < 60000 ? "M" : out < 200000 ? "L" : "XL");
const STACK_RE = /^[a-z0-9][a-z0-9.+#-]{0,23}$/;

async function buildCard(s, salt) {
  const cl = await classify(s.prompt);
  const pf = cl.preflight_params || {};
  const variant = pf.variant || cl.variant || "code";
  const card = { v: 2, variant, task_type: pf.task_type || cl.task_type, model: s.model, harness: "claude-code",
    tokens: s.tok, measured: ["tokens"], occurred_at: new Date(Math.floor(s.start / 86400000) * 86400000).toISOString() /* day precision only */, self_outcome: "unknown" };
  if (pf.subtype) card.subtype = pf.subtype;
  if (s.active >= 10) { card.duration_s = Math.min(s.active, 30 * 86400); card.measured.push("duration"); }
  const scope = {};
  if (pf.spec) scope.spec = pf.spec;
  if (pf.grounding) scope.grounding = pf.grounding;
  let ev = null;
  if (variant === "code") {
    const st = (pf.stack || cl.stack || []).filter((t) => STACK_RE.test(t)).slice(0, 8);
    if (st.length) card.stack = st;
    ev = gitEvidence(s.cwd, s.start, s.end);
    if (ev?.remote) card.repo_hash = createHmac("sha256", salt).update(ev.remote).digest("hex").slice(0, 32);
    if (ev?.commits) { Object.assign(scope, ev.scope || {}); card.self_outcome = "success"; }
    if (!scope.files) card.size = sizeFromTokens(s.tok.out); // no git scope: size from how much the model produced
  }
  if (Object.keys(scope).length) card.scope = scope;
  return { card, committed: !!ev?.commits };
}

// ---- server calls ----
async function post(p, body, key) {
  let r;
  for (let i = 0; ; i++) { // a deploy or network blip must not stop a long import: wait and retry
    try { r = await fetchPost(p, body, key); break; } catch (e) { if (i >= 40) throw e; console.log("network error, retrying in 30s:", e.message); await sleep(30000); }
  }
  return r;
}
async function fetchPost(p, body, key) {
  const r = await fetch(BASE + p, { method: "POST", headers: { "content-type": "application/json", "user-agent": "ondorio-import/1", ...(key ? { authorization: "Bearer " + key } : {}) }, body: JSON.stringify(body) });
  const t = await r.text(); let j; try { j = JSON.parse(t); } catch { j = { raw: t.slice(0, 200) }; }
  return { status: r.status, body: j };
}

async function main() {
  const root = path.join(os.homedir(), ".claude", "projects");
  const files = [];
  for (const d of fs.readdirSync(root)) {
    const dir = path.join(root, d); let st; try { st = fs.statSync(dir); } catch { continue; }
    if (!st.isDirectory()) continue;
    for (const f of fs.readdirSync(dir)) if (f.endsWith(".jsonl")) files.push({ f: path.join(dir, f), project: d });
  }
  const state = readJSON(STATE, { device: null, sessions: {} });
  const skipped = {}, cards = [], skip = (why) => { skipped[why] = (skipped[why] || 0) + 1; };
  if (!state.salt) state.salt = randomBytes(16).toString("hex");
  const live = Date.now() - 3 * 3600 * 1000; // sessions still active (including this one) are left for a later run
  for (const { f, project } of files) {
    const s = await parseSession(f);
    if (!s.start || !s.model || s.tok.in + s.tok.out + s.tok.cached === 0 || !s.prompt || s.userMsgs < 1) { skip("no model, tokens or prompt"); continue; }
    if (s.end > live) { skip("still active (last 3h)"); continue; }
    if (SINCE && s.start < SINCE) { skip("before --since"); continue; }
    if (state.sessions[s.sid]) { skip("already imported"); continue; }
    if (Date.now() - s.start > 395 * 86400 * 1000) { skip("older than 395 days"); continue; }
    let built; try { built = await buildCard(s, state.salt); } catch (e) { console.error("classify failed (is the local Ondorio server running on " + CLS + "?):", e.message); process.exit(3); }
    cards.push({ sid: s.sid, project, ...built });
    if (LIMIT && cards.length >= LIMIT) break;
  }
  fs.mkdirSync(CFG, { recursive: true });
  fs.writeFileSync(PREVIEW, cards.map((c) => JSON.stringify({ project: c.project, committed: c.committed, card: c.card })).join("\n") + "\n");
  const tally = (f) => { const m = {}; for (const c of cards) { const k = f(c); m[k] = (m[k] || 0) + 1; } return Object.entries(m).sort((a, b) => b[1] - a[1]); };
  console.log(`${cards.length} cards ready (of ${files.length} session files). Skipped:`, skipped);
  console.log("variant:", tally((c) => c.card.variant), "\ntask_type:", tally((c) => c.card.task_type).slice(0, 10), "\nmodel:", tally((c) => c.card.model).slice(0, 8));
  console.log("self_outcome:", tally((c) => c.card.self_outcome), "\nwith git scope:", cards.filter((c) => c.card.scope?.files).length, "\nproject (local view only):", tally((c) => c.project));
  console.log("Preview written to", PREVIEW);
  if (!PUSH) { console.log("Dry run: nothing was sent. Re-run with --push to send."); return; }

  writeJSON(STATE, state, 0o600);
  if (!state.device) {
    const r = await post("/v1/devices", {});
    if (r.status !== 201 && r.status !== 200) { console.error("device registration failed", r.status, r.body); process.exit(4); }
    state.device = r.body.device_key || r.body.key; writeJSON(STATE, state, 0o600);
  }
  const gap = Math.ceil(3600 / PER_HOUR) * 1000;
  let sent = 0;
  for (const c of cards) {
    const r = await post("/v1/receipts", c.card, state.device);
    if (r.status === 429) { console.log("rate limited; waiting 10 minutes"); await sleep(600000); cards.push(c); continue; }
    if (r.status !== 201) { console.error("rejected", r.status, JSON.stringify(r.body).slice(0, 200)); state.sessions[c.sid] = { error: r.status }; writeJSON(STATE, state, 0o600); continue; }
    const id = r.body.receipt_id; state.sessions[c.sid] = { receipt_id: id };
    if (c.committed) { const o = await post("/v1/outcomes", { receipt_id: id, source: "client", committed: true }, state.device); state.sessions[c.sid].outcome = o.status; }
    writeJSON(STATE, state, 0o600); sent++;
    console.log(`sent ${sent}/${cards.length} ${id}`);
    await sleep(gap);
  }
  console.log("done");
}
main().catch((e) => { console.error(e); process.exit(1); });
