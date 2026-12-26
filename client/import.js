// `ondorio import`: a local report on your past Claude Code and Codex sessions, plus an opt-in anonymous contribution.
// The report runs entirely on this machine and sends nothing. Session logs are read for: timestamps, model name, token counts,
// the working directory (to ask git what landed) and the first prompt, which is matched against local keyword rules and then
// discarded. Only with --contribute (and an explicit yes) are enum/number cards sent: never prompts, paths, repo names,
// branch names, commit messages or code.
import { execFileSync } from "node:child_process";
import { createHmac } from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import readline from "node:readline";
import zlib from "node:zlib";

export const VERSION = JSON.parse(fs.readFileSync(new URL("./package.json", import.meta.url), "utf8")).version;
export const HASH_SCHEME = 2; // 1: up to 0.7.5, where the salt could come from the key; 2: the machine's own or the team's salt
// Every git, gh and glab call goes through here. A cloned repository is data: it can carry a directory that git would read as
// a repository of its own, whose config names a command to run. So git only opens such a directory when told to by name, runs no
// file system monitor or hook, and no program is taken from a relative PATH entry or a project's node_modules.
const SAFE_GIT = [["core.fsmonitor", "false"], ["safe.bareRepository", "explicit"], ["core.hooksPath", "/dev/null"]];
function safeEnv() {
  const env = { ...process.env }; // the settings travel in the environment too, so the git that gh and glab start has them
  const n = Number(env.GIT_CONFIG_COUNT) || 0;
  SAFE_GIT.forEach(([k, v], i) => { env["GIT_CONFIG_KEY_" + (n + i)] = k; env["GIT_CONFIG_VALUE_" + (n + i)] = v; });
  env.GIT_CONFIG_COUNT = String(n + SAFE_GIT.length);
  const name = Object.keys(env).find((k) => (process.platform === "win32" ? k.toUpperCase() === "PATH" : k === "PATH")) || "PATH";
  env[name] = (env[name] || "").split(path.delimiter).filter((d) => path.isAbsolute(d) && !/[\\/]node_modules[\\/]\.bin[\\/]?$/.test(d)).join(path.delimiter);
  return env;
}
// Windows looks in the current folder before PATH, so there the program is found here and started by its full path
function program(bin, env) {
  if (process.platform !== "win32") return bin;
  const dirs = (env[Object.keys(env).find((k) => k.toUpperCase() === "PATH")] || "").split(path.delimiter);
  const hit = dirs.flatMap((d) => [".exe", ".com"].map((x) => path.join(d, bin + x))).find((f) => fs.existsSync(f));
  if (!hit) throw Object.assign(new Error(bin + " not found"), { code: "ENOENT" });
  return hit;
}
export function execSafe(bin, args, opts = {}) {
  const env = safeEnv();
  return execFileSync(program(bin, env), bin === "git" ? [...SAFE_GIT.flatMap(([k, v]) => ["-c", `${k}=${v}`]), ...args] : args, { ...opts, env });
}

// Optional fields that older servers may not know. When one rejects a card or an outcome for them, it is sent again without them.
export const NEW_CARD_FIELDS = ["client_version", "size_source", "duration_missing", "tokens_missing", "test_evidence", "tests_touched", "test_rule", "classify_confidence", "classify_runner_up", "classify_version", "label_source", "repo_hash_scheme", "salt_scope", "derived_source", "preflight_used", "reference", "run_id", "lost_since_last", "declined_since_last", "abort_reason", "human_stops", "approvals_by", "permission_scope", "permission_granted", "remainder_named", "acceptance_changed", "replay", "model_chosen_by", "observed_model", "harness_version"];
export const NEW_OUTCOME_FIELDS = ["ci_status", "ci_reason", "checks_required", "match", "match_share", "lines_gone_7d", "survival_method", "repo_commits_in_window", "changed_later", "closed_reason"];
const SIGNALS = ["committed", "ci_passed", "pr_merged", "survived_7d", "rewritten", "accepted", "edited", "reused"];
const without = (o, names) => Object.fromEntries(Object.entries(o).filter(([k]) => !names.includes(k)));
export function withoutNewFields(card) {
  const c = without(card, NEW_CARD_FIELDS);
  if (c.tokens) c.tokens = without(c.tokens, ["cache_write", "scope"]);
  return c;
}
export const rejectsNewFields = (e, names) => e.status === 400 && (/unknown field/i.test(e.message) || [...names, "cache_write"].some((n) => e.message.includes(n)));
export const hasSignal = (o) => SIGNALS.some((k) => o[k] !== undefined);
// Sends an outcome. To an older server, without the fields it does not know; false when nothing it knows was left to send.
export async function postOutcome(http, body, key) {
  try { await http("POST", "/v1/outcomes", body, key); return true; }
  catch (e) {
    if (!NEW_OUTCOME_FIELDS.some((k) => body[k] !== undefined) || !(rejectsNewFields(e, NEW_OUTCOME_FIELDS) || (e.status === 400 && /at least one signal/.test(e.message)))) throw e;
    if (!hasSignal(body)) return false;
    await http("POST", "/v1/outcomes", without(body, NEW_OUTCOME_FIELDS), key);
    return true;
  }
}

// ---------- local ledger ----------
// What was given up on or closed, and two counts that go out only inside a card that is being sent anyway: cards lost since the
// last one, and cards the user declined to send. Kept in the client's own folder; nothing else in it is ever sent.
const ledgerPath = () => path.join(path.dirname(STATE()), "ledger.json");
export function readLedger() {
  let l; try { l = JSON.parse(fs.readFileSync(ledgerPath(), "utf8")); } catch { l = {}; }
  return { dropped: l.dropped || [], closed: l.closed || [], counts: l.counts || {} };
}
function changeLedger(api, change) {
  try {
    const l = readLedger();
    change(l, api ? (l.counts[api] ||= { lost: 0, declined: 0, imports: 0 }) : undefined);
    fs.mkdirSync(path.dirname(ledgerPath()), { recursive: true });
    fs.writeFileSync(ledgerPath(), JSON.stringify(l) + "\n", { mode: 0o600 });
  } catch { /* best effort: a ledger that cannot be written must not stop a card */ }
}
const stamp = () => new Date().toISOString();
export const noteDropped = (api, what, lost) => changeLedger(api, (l, c) => { l.dropped = [...l.dropped, { at: stamp(), ...what }].slice(-100); if (lost) c.lost++; });
export const noteClosed = (what) => changeLedger(null, (l) => { l.closed = [...l.closed, { at: stamp(), ...what }].slice(-100); });
export const noteDeclined = (api) => changeLedger(api, (l, c) => { c.declined++; });
// an import preview the user said no to: the latest one counts, so asking twice does not count the same sessions twice
export const noteImportDeclined = (api, n) => changeLedger(api, (l, c) => { c.imports = n; });
export const clearDeclined = (api, importsOnly) => changeLedger(api, (l, c) => { c.imports = 0; if (!importsOnly) c.declined = 0; });
export function pendingCounts(api, { imports = true } = {}) {
  const c = readLedger().counts[api] || {};
  const lost = c.lost || 0, declined = (c.declined || 0) + (imports ? c.imports || 0 : 0);
  return { ...(lost ? { lost_since_last: Math.min(lost, 10000) } : {}), ...(declined ? { declined_since_last: Math.min(declined, 10000) } : {}) };
}
export const countsSent = (api, sent) => { if (Object.keys(sent).length) changeLedger(api, (l, c) => {
  c.lost = Math.max(0, c.lost - (sent.lost_since_last || 0));
  const d = sent.declined_since_last || 0, fromImports = Math.min(d, c.imports || 0);
  c.imports -= fromImports;
  c.declined = Math.max(0, c.declined - (d - fromImports));
}); };

// files the repository's own .gitattributes marks linguist-generated: not work either
export function markedGenerated(top, files) {
  const marked = new Set();
  if (!top || !files.length) return marked;
  let text;
  try { text = execSafe("git", ["-C", top, "check-attr", "-z", "--stdin", "linguist-generated"], { input: files.join("\0") + "\0", encoding: "utf8", stdio: ["pipe", "pipe", "ignore"], timeout: 20000, maxBuffer: 16 << 20 }); }
  catch { return marked; }
  const t = text.split("\0");
  for (let i = 0; i + 2 < t.length; i += 3) if (t[i + 2] === "set" || t[i + 2] === "true") marked.add(t[i]);
  return marked;
}
const bucket = (n, edges, names) => { for (let i = 0; i < edges.length; i++) if (n <= edges[i]) return names[i]; return names[names.length - 1]; };
const FILE_B = ["1", "2-3", "4-10", "11-30", "31+"], LOC_B = ["1-19", "20-99", "100-399", "400-1499", "1500+"];
// lockfiles and generated or vendored output: not work, so not part of a task's size
export const GENERATED = /(^|\/)(package-lock\.json|npm-shrinkwrap\.json|yarn\.lock|pnpm-lock\.yaml|bun\.lockb?|cargo\.lock|go\.sum|composer\.lock|gemfile\.lock|poetry\.lock|uv\.lock|pipfile\.lock|podfile\.lock|flake\.lock|mix\.lock|packages\.lock\.json|package\.resolved|gradle\.lockfile|\.terraform\.lock\.hcl)$|\.min\.(js|css)$|\.(js|css)\.map$|(_pb2(_grpc)?\.pyi?|\.pb(\.gw)?\.go|_generated\.go|\.g\.dart|\.freezed\.dart|\.generated\.[a-z]+|\.snap)$|(^|\/)(node_modules|vendor|dist|__generated__|__snapshots__)\//i;
export const LAYERS = [
  ["tests", /(^|\/)(tests?|specs?|__tests__|e2e)\/|\.(test|spec)\.|_test\.|test_[^/]*\.py$/i], ["database", /(^|\/)(migrations?|schema|prisma|sql|db)\/|\.sql$/i],
  ["infra", /dockerfile|docker-compose|\.tf$|(^|\/)(k8s|helm|terraform|ansible|\.github\/workflows|\.circleci)\//i], ["docs", /\.mdx?$|(^|\/)docs?\//i],
  ["mobile", /(^|\/)(ios|android)\/|\.(swift|kt)$/i], ["build", /(^|\/)(package\.json|pnpm-lock|yarn\.lock|go\.(mod|sum)|cargo\.(toml|lock)|makefile|build\.gradle|pom\.xml|tsconfig|vite\.config|webpack)/i],
  ["config", /\.(ya?ml|toml|ini|env|json)$|(^|\/)config\//i], // a directory name alone does not make server code frontend: not server languages, not under api/ or server/
  ["frontend", /\.(tsx|jsx|vue|svelte|css|scss|html)$|^(?!(.*\/)?(api|server)\/)(?!.*\.(go|py|rb|java|rs|php|cs|exs?|scala)$)(.*\/)?(components|pages|ui|frontend|web|public|styles?)\//i],
  ["backend", /\.(go|py|rb|java|rs|php|cs|ex|exs|scala|js|ts)$|(^|\/)(api|server|backend|services?|handlers?|controllers?|routes?|cmd|internal)\//i],
];
// First-prompt keyword rules, most specific first. Coarse on purpose: no match means "unclassified", never a guess.
export const TASK_RULES = [
  ["migration", /\b(migrat|upgrade|port(ing)? (to|from)|rewrite in|convert (it )?to)\b/i],
  ["test", /\b(tests?|unit tests?|coverage|e2e|playwright|cypress|jest|pytest)\b/i],
  ["docs", /\b(readme|docs?|documentation|changelog|docstring)\b/i],
  ["infra", /\b(docker|dockerfile|compose|terraform|kubernetes|k8s|helm|ci\b|pipeline|github actions|deploy|nginx|caddy|ansible)\b/i],
  ["review", /\b(review|audit|look over|code review)\b/i],
  ["refactor", /\b(refactor|clean ?up|restructur|reorgani[sz]e|rename|dedup|simplif|extract)\b/i],
  ["bugfix", /\b(fix|bug|broken|crash|error|exception|fails?|failing|not working|doesn'?t work|regression|wrong)\b/i],
  ["feature", /\b(add|implement|build|create|make|support|new|introduce|allow)\b/i],
];
// Everyday (non-code) domains: same vocabulary as the server taxonomy. Business-development work (outreach, partnerships, pitches,
// proposals, sales, leads) is filed under "marketing" or "legal-finance"; no match means "other". Rules are keyword-only and local.
export const NORMAL_RULES = [
  ["translation", /\b(translat\w*|localiz\w*|localis\w*)\b/i],
  ["legal-finance", /\b(contract\w*|nda|legal|lawyer|tax\w*|invoice\w*|budget\w*|accounting|bookkeeping|payroll|terms and conditions|privacy policy|quote|business plan)\b/i],
  ["career", /\b(resume|cv|cover letter|interview\w*|job search|salary|linkedin profile|recruit\w*|hiring)\b/i],
  ["education", /\b(teach\w*|learn\w*|student\w*|lesson\w*|tutor\w*|quiz\w*|study|exam\w*|homework|explain)\b/i],
  ["data", /\b(csv|spreadsheet|excel|dataset|rows|columns|sql|json|extract (the )?data|clean(ing)? (the )?data)\b/i],
  ["support", /\b(customer (support|service|reply)|ticket\w*|complaint\w*|helpdesk|reply to (the )?(customer|client|user))\b/i],
  ["design", /\b(logo|mockup\w*|wireframe\w*)\b/i], // visual artefacts win over the "landing page" marketing keyword
  ["marketing", /\b(marketing|campaign\w*|brand\w*|advert\w*|promo\w*|seo|landing page|newsletter|social media|outreach|partnership\w*|prospect\w*|leads?|lead gen\w*|pitch\w*|proposal\w*|sales|deal|investor\w*|b2b|go.to.market|cold (email|call)\w*)\b/i],
  ["design", /\b(design\w*|logo|mockup\w*|wireframe\w*|naming|brand name|ui|ux)\b/i],
  ["operations", /\b(process\w*|policy|policies|procedure\w*|meeting\w*|sop|workflow\w*|compliance|onboarding|vendor\w*|procurement)\b/i],
  ["analysis", /\b(analy[sz]\w*|assess\w*|evaluat\w*|pros and cons|trade.?offs?|root cause|forecast\w*|decide|decision)\b/i],
  ["planning", /\b(plan\w*|schedule\w*|roadmap\w*|strategy|itinerary|organi[sz]e)\b/i],
  ["research", /\b(research\w*|find out|look up|investigate|sources|literature|compare|competitor\w*|market)\b/i],
  ["writing", /\b(write|writing|draft\w*|essay|article|blog|post|email|letter|summar\w*|rewrite|proofread|edit|poem|story)\b/i],
  ["personal", /\b(travel|recipe\w*|trip|vacation|gift|workout|family|friend\w*|shopping)\b/i],
];
export const classifyNormal = (t) => { for (const [k, re] of NORMAL_RULES) if (re.test(t)) return k; return "other"; };
export const classifyPrompt = (t) => { for (const [k, re] of TASK_RULES) if (re.test(t)) return k; return undefined; };
const sizeFromTokens = (n) => (n < 15000 ? "S" : n < 60000 ? "M" : n < 200000 ? "L" : "XL");
const median = (a) => { if (!a.length) return undefined; const s = [...a].sort((x, y) => x - y), m = s.length >> 1; return s.length % 2 ? s[m] : (s[m - 1] + s[m]) / 2; };
const pct = (a, b) => (b ? Math.round((100 * a) / b) + "%" : "-");
const fmtDur = (s) => (s === undefined ? "-" : s < 90 ? Math.round(s) + "s" : s < 5400 ? Math.round(s / 60) + "m" : (s / 3600).toFixed(1) + "h");
const fmtTok = (n) => (n === undefined ? "-" : n >= 1e6 ? (n / 1e6).toFixed(1) + "M" : n >= 1e3 ? Math.round(n / 1e3) + "k" : String(Math.round(n)));

function git(cwd, a) { try { return execSafe("git", ["-C", cwd, ...a], { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"], timeout: 20000 }).trim(); } catch { return null; } }

function gitEvidence(cwd, startMs, endMs) {
  if (!cwd || !fs.existsSync(cwd) || git(cwd, ["rev-parse", "--show-toplevel"]) === null) return { isRepo: false };
  const remote = git(cwd, ["remote", "get-url", "origin"]);
  const email = git(cwd, ["config", "user.email"]);
  if (!email) return { isRepo: true, commits: 0, remote }; // without an author filter, other people's commits could be mistaken for this session's work
  const since = Math.floor(startMs / 1000) - 60, until = Math.floor(endMs / 1000) + 1800;
  const shas = (git(cwd, ["log", "--all", "--no-merges", `--author=${email}`, `--since=@${since}`, `--until=@${until}`, "--format=%H"]) || "").split("\n").filter(Boolean);
  if (!shas.length) return { isRepo: true, commits: 0, remote };
  const files = new Set(); let loc = 0;
  const rows = shas.slice(0, 50).flatMap((sha) => (git(cwd, ["show", "--numstat", "--format=", sha]) || "").split("\n").filter(Boolean).map((l) => l.split("\t")));
  const marked = markedGenerated(git(cwd, ["rev-parse", "--show-toplevel"]), [...new Set(rows.map((r) => r[2]))]);
  for (const [a, d, f] of rows) {
    if (GENERATED.test(f) || marked.has(f)) continue;
    files.add(f); loc += (/^\d+$/.test(a) ? +a : 0) + (/^\d+$/.test(d) ? +d : 0);
  }
  const counts = {};
  for (const f of files) { const h = LAYERS.find(([, re]) => re.test(f)); if (h) counts[h[0]] = (counts[h[0]] || 0) + 1; }
  const layers = Object.entries(counts).sort((a, b) => b[1] - a[1]).slice(0, 5).map(([k]) => k);
  const scope = {};
  if (files.size) { scope.files = bucket(files.size, [1, 3, 10, 30], FILE_B); scope.loc = bucket(loc, [19, 99, 399, 1499], LOC_B); if (layers.length) scope.layers = layers; }
  return { isRepo: true, commits: shas.length, scope, remote, shas: shas.slice(0, 20) };
}

// Did the work stick? Same definitions as the live `settle`: survived_7d = on the default branch and not reverted there; rewritten =
// share of the lines it added that git blame no longer attributes to it two weeks on. Anything git cannot show (a squash-merge, an
// unmerged branch even while checked out, work under a week old, a change blame cannot measure, such as one that only deletes) is
// left out: "unknown" is never reported as a success or a failure, and no rewritten share is guessed from other people's deletions.
// Commit ids stay on this machine.
const DAY_S = 86400;
// The default-branch refs that exist here; only a repository with none of them is judged by what is checked out.
function mainRefs(cwd) {
  const refs = ["refs/remotes/origin/HEAD", "refs/heads/main", "refs/heads/master", "refs/remotes/origin/main", "refs/remotes/origin/master"].filter((r) => git(cwd, ["rev-parse", "--verify", "-q", r]) !== null);
  return refs.length ? refs : ["HEAD"];
}
// How much of what the session added was still attributed to it when the change was two weeks old (git blame at that snapshot).
// Deletions alone would overstate a rewrite in files that other people keep editing: they count every removed line, not only the session's.
// The repository as it was on the default branch `days` after the newest commit; null if the work was merged only later.
function snapshotAt(cwd, shas, times, ref, days) {
  const top = git(cwd, ["rev-parse", "--show-toplevel"]); // the paths below are relative to the top of the repository
  const snap = top && git(top, ["rev-list", "-1", "--first-parent", `--before=@${Math.max(...times) + days * DAY_S}`, ref]);
  if (!snap || shas.some((sha) => git(top, ["merge-base", "--is-ancestor", sha, snap]) === null)) return null;
  return { top, snap };
}
// The text files a commit added lines to, with the number of lines and the name before a rename.
function addedTo(top, sha) {
  const tokens = (git(top, ["show", "--numstat", "-z", "-M", "--format=", sha]) || "").split("\0"), out = [];
  for (let i = 0; i < tokens.length; i++) {
    const m = tokens[i].match(/^\n*(\d+|-)\t(?:\d+|-)\t([\s\S]*)$/);
    if (!m) continue;
    let file = m[2], old = m[2];
    if (!file) { old = tokens[++i]; file = tokens[++i]; } // a rename: the old name, then the new one
    if (m[1] === "-" || !Number(m[1])) continue; // binary, or no added lines
    out.push({ file, old, added: Number(m[1]) });
  }
  return out;
}
// Returns the share of added lines no longer attributed to the session's commits, or null when blame cannot answer.
// `restored` are commits that brought the work back after a revert: lines blame gives to them are still the session's.
function blameLoss(cwd, shas, times, ref, days = 14, restored = []) {
  const at = snapshotAt(cwd, shas, times, ref, days);
  if (!at) return null;
  const { top, snap } = at;
  const mine = new Set([...shas, ...restored].map((s) => s.toLowerCase()));
  const files = new Set(); let added = 0;
  for (const sha of shas) {
    const own = addedTo(top, sha);
    if (!own.length) continue;
    for (const o of own) added += o.added;
    const names = namesAt(top, sha, snap, own.map((o) => o.file));
    if (!names) return null;
    for (const f of names) files.add(f);
  }
  if (!added || files.size > 60) return null;
  let kept = 0;
  for (const f of files) {
    let out;
    try { out = execSafe("git", ["-C", top, "blame", "--porcelain", "-w", "-M", snap, "--", f], { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"], timeout: 20000, maxBuffer: 64 << 20 }); }
    catch { return null; }
    for (const m of out.matchAll(/^([0-9a-f]{40}) \d+ \d+ (\d+)$/gm)) if (mine.has(m[1])) kept += Number(m[2]);
  }
  return Math.max(0, Math.min(1, Math.round((1 - kept / added) * 1000) / 1000));
}
// Where the lines of `own` (files as of `sha`) can be found at `snap`: the same names, plus every name they were renamed to on the
// way. Null when git cannot say: a file was removed in a commit that also added files (it may have been moved and rewritten), or it
// is missing and no commit shows its removal. A file that was simply deleted adds no name: its lines are lost.
function namesAt(cwd, sha, snap, own) {
  const log = git(cwd, ["log", "--topo-order", "--reverse", "-M", "-l0", "--name-status", "-z", "--format=%x01", `${sha}..${snap}`]);
  if (log === null) return null;
  const chains = own.map((file) => ({ names: new Set([file]), deleted: false }));
  for (const commit of log.split("\x01")) {
    const tokens = commit.split("\0"), deleted = [];
    let adds = false;
    for (let i = 0; i < tokens.length; i++) {
      const status = tokens[i].trim();
      if (!/^[A-Z]\d*$/.test(status)) continue;
      const file = tokens[++i];
      if (status[0] === "R" || status[0] === "C") { const to = tokens[++i]; for (const c of chains) if (c.names.has(file)) c.names.add(to); }
      else if (status === "A") adds = true;
      else if (status === "D") deleted.push(file);
    }
    for (const c of chains) if (deleted.some((d) => c.names.has(d))) { if (adds) return null; c.deleted = true; }
  }
  const present = [];
  for (const c of chains) {
    const here = [...c.names].filter((f) => git(cwd, ["cat-file", "-e", `${snap}:${f}`]) !== null);
    if (!here.length && !c.deleted) return null;
    present.push(...here);
  }
  return present;
}
// Looks at the files themselves: the share of the added lines that are there `days` later, however they got there. Null when
// that cannot be worked out (nothing was added, or a file cannot be followed or read). With `elsewhere`, the share of them that
// has turned up in other files changed since: a block cut into another file is neither kept nor lost as far as this can tell.
function linesPresent(cwd, shas, times, ref, days = 7, { elsewhere = false } = {}) {
  const at = snapshotAt(cwd, shas, times, ref, days);
  if (!at) return null;
  const { top, snap } = at;
  const count = (spec, into = new Map()) => {
    let text;
    try { text = execSafe("git", ["-C", top, "show", spec], { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"], timeout: 20000, maxBuffer: 16 << 20 }); }
    catch { return git(top, ["cat-file", "-e", spec]) === null ? into : null; } // not there at all, or too large to read
    for (const l of text.split("\n")) { const k = l.trim(); if (k) into.set(k, (into.get(k) || 0) + 1); }
    return into;
  };
  let need = 0, have = 0;
  for (const sha of shas) {
    for (const { file, old } of addedTo(top, sha)) {
      const names = namesAt(top, sha, snap, [file]);
      if (!names) return null;
      const before = count(`${sha}^:${old}`), after = count(`${sha}:${file}`), later = new Map();
      if (!before || !after) return null;
      let had0 = before;
      if (elsewhere) {
        const others = (git(top, ["diff", "--name-only", "-z", "--no-renames", sha, snap]) || "").split("\0").filter((f) => f && !names.includes(f)).slice(0, 60);
        had0 = new Map();
        if (others.some((f) => !count(`${sha}:${f}`, had0) || !count(`${snap}:${f}`, later))) return null;
      } else if (names.some((n) => !count(`${snap}:${n}`, later))) return null;
      for (const [line, n] of after) {
        const added = n - (before.get(line) || 0);
        if (added <= 0 || (elsewhere && line.length < 5)) continue; // a brace or a blank turns up anywhere
        need += added;
        have += Math.max(0, Math.min(added, (later.get(line) || 0) - (had0.get(line) || 0)));
      }
    }
  }
  return need ? have / need : null;
}
// Follows `git revert` messages up to `until`: is the commit undone, and which commits brought it back (a revert of the revert)?
function revertState(cwd, sha, refs, until, seen = new Set()) {
  const found = new Set();
  for (const r of refs) {
    for (const l of (git(cwd, ["log", "--format=%H %ct", "--fixed-strings", "--grep=This reverts commit " + sha, r]) || "").split("\n")) {
      const [commit, ct] = l.split(" ");
      if (commit && Number(ct) <= until) found.add(commit);
    }
  }
  const by = [], restored = []; let reapplied = false; // by: the reverts still in force
  for (const revert of found) {
    if (seen.has(revert)) continue;
    seen.add(revert);
    const s = revertState(cwd, revert, refs, until, seen);
    if (s.undone) { reapplied = true; restored.push(...s.by, ...s.restored); } else by.push(revert);
  }
  return { undone: by.length > 0, by, reapplied, restored };
}
const round = (x) => Math.round(x * 1000) / 1000;
// Commits by anyone on the branch in the week after the work, its own left out: whether nobody touched the repository or it was
// used and kept.
function commitsInWindow(cwd, ref, shas, newest) {
  const list = git(cwd, ["rev-list", `--since=@${newest}`, `--until=@${newest + 7 * DAY_S}`, ref]);
  return list === null ? undefined : list.split("\n").filter((c) => c && !shas.includes(c)).length;
}
export function survivalEvidence(cwd, shas, { now = Date.now() } = {}) {
  if (!cwd || !shas?.length) return {};
  const refs = mainRefs(cwd), nowS = Math.floor(now / 1000);
  const times = shas.map((sha) => Number(git(cwd, ["show", "-s", "--format=%at", sha]))).filter(Boolean);
  if (times.length !== shas.length) return {}; // a commit is gone from this clone
  const newest = Math.max(...times);
  if (nowS - newest < 7 * DAY_S) return {};
  const on = (sha, r) => git(cwd, ["merge-base", "--is-ancestor", sha, r]) !== null;
  const ref = refs.find((r) => shas.every((sha) => on(sha, r)));
  // only the first week counts, so the answer does not depend on when this happens to be asked
  const reverts = shas.map((sha) => revertState(cwd, sha, refs, newest + 7 * DAY_S));
  const restored = reverts.flatMap((x) => x.restored);
  const present = () => (ref ? linesPresent(cwd, shas, times, ref) : null);
  const out = {};
  const say = (survived, method, gone) => Object.assign(out, { survived_7d: survived }, method ? { survival_method: method } : {}, gone === undefined ? {} : { lines_gone_7d: round(gone) });
  if (reverts.some((x) => x.undone)) {
    // the message says it was reverted; the files may show it was put back by hand, or only partly taken out
    const share = present();
    if (share === null || share <= 0.1) say(false, "revert_message", share === null ? undefined : 1 - share);
    else if (share === 1) say(true);
    else return out;
  } else if (ref) {
    // undone by hand: no revert message, but by day seven almost none of the added lines are left
    const gone = blameLoss(cwd, shas, times, ref, 7, restored);
    if (gone === null) return out; // cannot tell what is left, so neither survived nor lost
    if (gone < 0.9) say(true, "blame", gone);
    else {
      // blame credits lines that were taken out and put back to whoever put them back, so look at the files too
      const share = present();
      if (share === 1) say(true);
      else if (reverts.some((x) => x.reapplied) && !(share !== null && share <= 0.1)) return out;
      else if ((linesPresent(cwd, shas, times, ref, 7, { elsewhere: true }) || 0) >= 0.5) return out; // moved into another file
      else say(false, "blame", gone);
    }
  } else return out;
  if (out.survived_7d && ref && nowS - newest >= 14 * DAY_S) {
    const lost = blameLoss(cwd, shas, times, ref, 14, restored);
    // all of it blamed on others while the files still hold it: put back by hand, which blame cannot measure
    if (lost !== null && !(lost >= 0.9 && linesPresent(cwd, shas, times, ref, 14) === 1)) out.rewritten = lost;
  }
  const commits = ref ? commitsInWindow(cwd, ref, shas, newest) : undefined;
  if (commits !== undefined) out.repo_commits_in_window = commits;
  return out;
}

// Was any of the added lines changed or removed after day fourteen? Not a failure: code moves on. Undefined when git cannot tell.
export function changedLater(cwd, shas, { now = Date.now() } = {}) {
  if (!cwd || !shas?.length) return undefined;
  const times = shas.map((sha) => Number(git(cwd, ["show", "-s", "--format=%at", sha]))).filter(Boolean);
  if (times.length !== shas.length) return undefined;
  const days = Math.ceil((now / 1000 - Math.max(...times)) / DAY_S) + 1;
  if (days <= 15) return undefined;
  const ref = mainRefs(cwd).find((r) => shas.every((sha) => git(cwd, ["merge-base", "--is-ancestor", sha, r]) !== null));
  if (!ref) return undefined;
  const then = linesPresent(cwd, shas, times, ref, 14), today = linesPresent(cwd, shas, times, ref, days);
  return then === null || today === null ? undefined : today < then;
}

function promptText(m) {
  const c = m?.content;
  const t = typeof c === "string" ? c : Array.isArray(c) ? c.filter((x) => x?.type === "text").map((x) => x.text).join("\n") : "";
  return t.replace(/<(system-reminder|local-command-[a-z]+|command-[a-z]+|pasted_content[^>]*)>[\s\S]*?<\/\1>/g, " ").replace(/<[^>]{1,80}>/g, " ").replace(/\s+/g, " ").trim();
}

// Approach evidence from tool use, as booleans only (never commands, paths or content), main thread only.
const TEST_RE = /\b(npm (run )?test|pnpm (run )?test|yarn test|bun test|pytest|go test|cargo test|jest|vitest|mocha|rspec|phpunit|mvn test|gradle test|dotnet test|make test)\b/;
const EDIT_TOOLS = new Set(["Edit", "Write", "MultiEdit", "NotebookEdit"]), READ_TOOLS = new Set(["Read", "Grep", "Glob"]);
function toolSignals() {
  const sg = { edited: false, reads: 0, plan: false, sub: false, testFirst: false, readFirst: false };
  return { sg, on(b) {
    const n = b?.name;
    if (n === "ExitPlanMode") sg.plan = true;
    else if (n === "Task" || n === "Agent") sg.sub = true;
    else if (EDIT_TOOLS.has(n)) { if (!sg.edited) { sg.edited = true; sg.readFirst = sg.reads >= 3; } }
    else if (READ_TOOLS.has(n)) { if (!sg.edited) sg.reads++; }
    else if (n === "Bash" && !sg.edited && typeof b.input?.command === "string" && TEST_RE.test(b.input.command)) sg.testFirst = true;
  } };
}

// What a session log itself says about the model and the tool's version. Anything unusual is left out.
export function observed(model, version) {
  const ok = (v) => typeof v === "string" && /^[A-Za-z0-9._+-]{1,40}$/.test(v);
  return { ...(ok(model) ? { observed_model: model } : {}), ...(ok(version) ? { harness_version: version } : {}) };
}

// "in" includes what was written to the cache; cache_write says how much of it that was
export function sumUsage(usages) {
  const t = { in: 0, out: 0, cached: 0, cache_write: 0 };
  for (const u of usages) { t.in += (u.input_tokens || 0) + (u.cache_creation_input_tokens || 0); t.cache_write += u.cache_creation_input_tokens || 0; t.out += u.output_tokens || 0; t.cached += u.cache_read_input_tokens || 0; }
  return t;
}
const codexTokens = (u) => ({ in: Math.max(0, (u.input_tokens || 0) - (u.cached_input_tokens || 0)) + (u.cache_write_input_tokens || 0), out: u.output_tokens || 0, cached: u.cached_input_tokens || 0, cache_write: u.cache_write_input_tokens || 0 });

// A session's subagents log to <session>/subagents/, next to <session>.jsonl.
export const subagentLogs = (log) => listFiles(path.join(log.replace(/\.jsonl$/, ""), "subagents"), 2);

async function parseSession(file) {
  const ts = [], byMsg = new Map(), models = {}, tools = toolSignals();
  let cwd = "", prompt = "", userMsgs = 0, version, scope = "session";
  const rl = readline.createInterface({ input: fs.createReadStream(file, { encoding: "utf8" }), crlfDelay: Infinity });
  for await (const line of rl) {
    let o; try { o = JSON.parse(line); } catch { if (line.includes('"usage"')) scope = "partial"; continue; }
    const t = Date.parse(o.timestamp); if (t) ts.push(t);
    if (!cwd && o.cwd) cwd = o.cwd;
    if (o.version) version = o.version;
    if (o.type === "user" && !o.isSidechain && !o.toolUseResult) {
      const p = promptText(o.message);
      if (p.length >= 8) { userMsgs++; if (!prompt) prompt = p; }
    }
    if (o.type === "assistant" && o.message) {
      const m = o.message;
      if (m.model && !m.model.startsWith("<")) models[m.model] = (models[m.model] || 0) + 1;
      if (m.usage) byMsg.set(m.id || o.uuid, m.usage);
      if (!o.isSidechain && Array.isArray(m.content)) for (const b of m.content) if (b?.type === "tool_use") tools.on(b);
    }
  }
  for (const sub of subagentLogs(file)) { // only token counts: keyed by message id, so nothing is counted twice
    for await (const line of readline.createInterface({ input: fs.createReadStream(sub, { encoding: "utf8" }), crlfDelay: Infinity })) {
      let o; try { o = JSON.parse(line); } catch { if (line.includes('"usage"')) scope = "partial"; continue; }
      if (o.type === "assistant" && o.message?.usage) { byMsg.set(o.message.id || o.uuid, o.message.usage); if (scope === "session") scope = "session_subagents"; }
    }
  }
  const tok = sumUsage(byMsg.values());
  ts.sort((a, b) => a - b);
  let active = 0; for (let i = 1; i < ts.length; i++) { const g = (ts[i] - ts[i - 1]) / 1000; if (g <= 600) active += g; }
  const model = Object.entries(models).sort((a, b) => b[1] - a[1])[0]?.[0];
  return { sid: path.basename(file, ".jsonl"), cwd, prompt, userMsgs, model, tok, active: Math.round(active), start: ts[0], end: ts[ts.length - 1], signals: tools.sg, observed: observed(model, version), scope };
}


// Codex CLI / app rollouts: ~/.codex/sessions/YYYY/MM/DD/rollout-*.jsonl. Same rules: timestamps, model, token totals, cwd, first prompt (classified, then dropped).
async function parseCodexSession(file) {
  const ts = [], models = {};
  let cwd = "", prompt = "", sid = "", last = null, userMsgs = 0, version;
  const rl = readline.createInterface({ input: fs.createReadStream(file, { encoding: "utf8" }), crlfDelay: Infinity });
  for await (const line of rl) {
    let o; try { o = JSON.parse(line); } catch { continue; }
    const t = Date.parse(o.timestamp); if (t) ts.push(t);
    const p = o.payload || {};
    if (o.type === "session_meta") { sid = sid || p.id || ""; cwd = cwd || p.cwd || ""; version = version || p.cli_version; }
    else if (o.type === "turn_context") { cwd = cwd || p.cwd || ""; if (p.model) models[p.model] = (models[p.model] || 0) + 1; }
    else if (o.type === "event_msg" && p.type === "token_count" && p.info?.total_token_usage) last = p.info.total_token_usage;
    else if (o.type === "response_item" && p.type === "message" && p.role === "user") {
      const txt = (Array.isArray(p.content) ? p.content.filter((x) => x?.text).map((x) => x.text).join("\n") : "");
      if (!/^\s*(<|# AGENTS)/.test(txt)) { const q = promptText({ content: txt }); if (q.length >= 8) { userMsgs++; if (!prompt) prompt = q; } }
    }
  }
  const tok = codexTokens(last || {});
  ts.sort((a, b) => a - b);
  let active = 0; for (let i = 1; i < ts.length; i++) { const g = (ts[i] - ts[i - 1]) / 1000; if (g <= 600) active += g; }
  const real = Object.entries(models).filter(([m]) => !/auto-review/.test(m)).sort((a, b) => b[1] - a[1])[0]?.[0];
  return { sid: "codex-" + (sid || path.basename(file, ".jsonl")), cwd, prompt, userMsgs, model: real, tok, active: Math.round(active), start: ts[0], end: ts[ts.length - 1], harness: "codex", observed: observed(real, version), scope: "session" };
}

function listFiles(dir, depth) {
  const out = [];
  let ents; try { ents = fs.readdirSync(dir, { withFileTypes: true }); } catch { return out; }
  for (const e of ents) {
    const f = path.join(dir, e.name);
    if (e.isDirectory() && depth > 0) out.push(...listFiles(f, depth - 1)); else if (e.isFile() && e.name.endsWith(".jsonl")) out.push(f);
  }
  return out;
}

// This Codex session's token counts since `since` (seconds), from its rollout log: the running total now minus the total then.
// Null when there is no log, or more than one could be it.
export async function codexUsage(cwds, since, { home = os.homedir() } = {}) {
  const dir = path.join(process.env.CODEX_HOME || path.join(home, ".codex"), "sessions");
  const lines = (file) => readline.createInterface({ input: fs.createReadStream(file, { encoding: "utf8" }), crlfDelay: Infinity });
  let files = listFiles(dir, 4).filter((f) => { try { return fs.statSync(f).mtimeMs >= since * 1000; } catch { return false; } });
  const id = process.env.CODEX_THREAD_ID;
  if (/^[\w-]+$/.test(id || "")) files = files.filter((f) => path.basename(f).includes(id));
  else {
    const here = [];
    for (const f of files) {
      for await (const line of lines(f)) { // the first line says where the session runs
        try { if (cwds.includes(JSON.parse(line).payload?.cwd)) here.push(f); } catch { /* not a session */ }
        break;
      }
    }
    files = here;
  }
  if (files.length !== 1) return null;
  let before, last, model, version;
  for await (const line of lines(files[0])) {
    let o; try { o = JSON.parse(line); } catch { continue; }
    const p = o.payload || {};
    if (o.type === "session_meta") version = version || p.cli_version;
    else if (o.type === "turn_context" && p.model && !/auto-review/.test(p.model)) model = p.model;
    else if (p.type === "token_count" && p.info?.total_token_usage) { if (Date.parse(o.timestamp) / 1000 < since) before = p.info.total_token_usage; else last = p.info.total_token_usage; }
  }
  if (!last) return null;
  const delta = Object.fromEntries(["input_tokens", "cached_input_tokens", "cache_write_input_tokens", "output_tokens"].map((k) => [k, (last[k] || 0) - (before?.[k] || 0)]));
  if (Object.values(delta).some((v) => v < 0)) return null;
  const t = codexTokens(delta);
  return { tokens: t.in + t.out + t.cached > 0 ? { ...t, scope: "session" } : null, seen: observed(model, version) };
}

export async function scan({ home = os.homedir(), since = 0, exclude = [], withGit = true, source = "all" } = {}) {
  const claudeDir = path.join(home, ".claude", "projects"), codexDir = path.join(home, ".codex", "sessions");
  const found = [];
  if (source === "all" || source === "claude") {
    let dirs = []; try { dirs = fs.readdirSync(claudeDir); } catch { /* none */ }
    for (const d of dirs) {
      let list; try { list = fs.readdirSync(path.join(claudeDir, d)); } catch { continue; }
      for (const f of list) if (f.endsWith(".jsonl")) found.push({ file: path.join(claudeDir, d, f), project: d, kind: "claude" });
    }
  }
  if (source === "all" || source === "codex") for (const f of listFiles(codexDir, 4)) found.push({ file: f, project: "", kind: "codex" });
  if (!found.length) return { sessions: [], skipped: {}, rootDir: claudeDir, missing: true };
  const skipped = {}, skip = (w) => { skipped[w] = (skipped[w] || 0) + 1; };
  const live = Date.now() - 3 * 3600 * 1000, sessions = [];
  const ex = exclude.map((x) => x.toLowerCase());
  for (const { file, project, kind } of found) {
    if (project && ex.some((x) => project.toLowerCase().includes(x))) { skip("excluded by --exclude"); continue; }
    const s = kind === "codex" ? await parseCodexSession(file) : { ...(await parseSession(file)), harness: "claude-code" };
    if (ex.some((x) => s.cwd.toLowerCase().includes(x))) { skip("excluded by --exclude"); continue; }
    if (!s.start || !s.model || s.tok.in + s.tok.out + s.tok.cached === 0 || !s.prompt) { skip("no model, tokens or prompt"); continue; }
    if (s.end > live) { skip("still active (last 3h)"); continue; }
    if (since && s.start < since) { skip("before --since"); continue; }
    const ev = withGit ? gitEvidence(s.cwd, s.start, s.end) : { isRepo: false };
    s.git = ev;
    if (withGit && ev.commits) s.surv = survivalEvidence(s.cwd, ev.shas);
    s.variant = ev.isRepo ? "code" : "normal";
    s.task = s.variant === "code" ? classifyPrompt(s.prompt) : classifyNormal(s.prompt);
    s.prompt = undefined; // the prompt is never kept past classification
    s.project = project;
    sessions.push(s);
  }
  return { sessions, skipped, rootDir: claudeDir };
}

// ChatGPT data export (Settings > Data controls > Export): a .zip, an unzipped folder, or one conversations*.json. Read locally; each
// conversation yields: model (most-used model_slug), message timestamps (for active time), and the first user message, which is
// classified by the same local keyword rules and then dropped. The export has no token counts, so none are claimed.
const MAX_AGE_MS = 395 * 86400000; // the server rejects cards older than 400 days
function zipEntries(file) {
  const b = fs.readFileSync(file);
  let e = b.length - 22; while (e >= 0 && b.readUInt32LE(e) !== 0x06054b50) e--;
  if (e < 0) throw new Error("not a zip file");
  let n = b.readUInt16LE(e + 10), off = b.readUInt32LE(e + 16); const out = [];
  for (; n > 0; n--) {
    if (b.readUInt32LE(off) !== 0x02014b50) break;
    const method = b.readUInt16LE(off + 10), csize = b.readUInt32LE(off + 20), nl = b.readUInt16LE(off + 28), xl = b.readUInt16LE(off + 30), cl = b.readUInt16LE(off + 32), lho = b.readUInt32LE(off + 42);
    const name = b.toString("utf8", off + 46, off + 46 + nl);
    out.push({ name, read: () => { const lnl = b.readUInt16LE(lho + 26), lxl = b.readUInt16LE(lho + 28), start = lho + 30 + lnl + lxl, raw = b.subarray(start, start + csize); return method === 0 ? raw : zlib.inflateRawSync(raw); } });
    off += 46 + nl + xl + cl;
  }
  return out;
}
const isConvFile = (n) => /(^|\/)conversations(-\d+)?\.json$/.test(n);
function chatgptSources(p) {
  const st = fs.statSync(p);
  if (st.isDirectory()) return fs.readdirSync(p).filter(isConvFile).sort().map((f) => () => fs.readFileSync(path.join(p, f), "utf8"));
  if (/\.zip$/i.test(p)) return zipEntries(p).filter((z) => isConvFile(z.name)).sort((a, b) => a.name.localeCompare(b.name)).map((z) => () => z.read().toString("utf8"));
  return [() => fs.readFileSync(p, "utf8")];
}
const partsText = (c) => (Array.isArray(c?.parts) ? c.parts.filter((x) => typeof x === "string").join("\n") : typeof c?.text === "string" ? c.text : "");
export function parseChatgptConversation(c) {
  const msgs = Object.values(c.mapping || {}).map((n) => n?.message).filter(Boolean);
  const ts = [], models = {}; let prompt = "", firstT = Infinity, userMsgs = 0;
  for (const m of msgs) {
    const t = m.create_time ? m.create_time * 1000 : 0; if (t) ts.push(t);
    if (m.author?.role === "assistant" && m.metadata?.model_slug) models[m.metadata.model_slug] = (models[m.metadata.model_slug] || 0) + 1;
    if (m.author?.role === "user" && !m.metadata?.is_user_system_message) {
      const q = promptText({ content: partsText(m.content) });
      if (q.length >= 8) { userMsgs++; if (t && t < firstT || !prompt) { prompt = q; firstT = t || firstT; } }
    }
  }
  const model = Object.entries(models).sort((a, b) => b[1] - a[1])[0]?.[0] || c.default_model_slug || undefined;
  ts.sort((a, b) => a - b);
  let active = 0; for (let i = 1; i < ts.length; i++) { const g = (ts[i] - ts[i - 1]) / 1000; if (g <= 600) active += g; }
  const start = ts[0] || (c.create_time ? c.create_time * 1000 : 0), end = ts[ts.length - 1] || (c.update_time ? c.update_time * 1000 : start);
  return { sid: "chatgpt-" + (c.conversation_id || c.id || ""), cwd: "", prompt, userMsgs, model, tok: { in: 0, out: 0, cached: 0 }, active: Math.round(active), start, end, harness: "chatgpt" };
}
export function scanChatgpt(p, { since = 0, exclude = [], now = Date.now() } = {}) {
  let sources; try { sources = chatgptSources(p); } catch (e) { return { sessions: [], skipped: {}, error: `cannot read ${p}: ${e.message}` }; }
  if (!sources.length) return { sessions: [], skipped: {}, error: `no conversations*.json found in ${p}` };
  const skipped = {}, skip = (w) => { skipped[w] = (skipped[w] || 0) + 1; }, sessions = [];
  const ex = exclude.map((x) => x.toLowerCase());
  for (const read of sources) {
    let list; try { list = JSON.parse(read()); } catch { skip("unreadable file"); continue; }
    for (const c of Array.isArray(list) ? list : []) {
      const s = parseChatgptConversation(c);
      if (!s.sid || !s.start || !s.model || !s.prompt) { skip("no model or prompt"); continue; }
      if (!/^[a-z0-9][a-z0-9._:/@-]{1,63}$/.test(s.model)) { skip("unusual model name"); continue; }
      if (ex.some((x) => s.prompt.toLowerCase().includes(x) || (c.title || "").toLowerCase().includes(x))) { skip("excluded by --exclude"); continue; }
      if (s.end > now - 3 * 3600 * 1000) { skip("still active (last 3h)"); continue; }
      if (s.start < now - MAX_AGE_MS) { skip("older than 400 days (the server's limit)"); continue; }
      if (since && s.start < since) { skip("before --since"); continue; }
      s.git = { isRepo: false }; s.variant = "normal"; s.task = classifyNormal(s.prompt); s.prompt = undefined; s.project = "";
      sessions.push(s);
    }
  }
  return { sessions, skipped };
}

export function summarize(sessions) {
  const group = (keyFn) => {
    const m = {};
    for (const s of sessions) { const k = keyFn(s); if (k) (m[k] ||= []).push(s); }
    return Object.entries(m).map(([k, a]) => {
      const withGit = a.filter((s) => s.variant === "code" && s.git?.isRepo);
      return { key: k, sessions: a.length, median_active_s: median(a.map((s) => s.active).filter((x) => x >= 10)), median_output_tokens: median(a.map((s) => s.tok.out)),
        git_sessions: withGit.length, committed: withGit.filter((s) => s.git.commits > 0).length,
        surv_n: withGit.filter((s) => s.surv?.survived_7d !== undefined).length, surv_yes: withGit.filter((s) => s.surv?.survived_7d === true).length };
    }).sort((x, y) => y.sessions - x.sessions);
  };
  const dates = sessions.map((s) => s.start).sort((a, b) => a - b);
  return {
    sessions: sessions.length, code: sessions.filter((s) => s.variant === "code").length, normal: sessions.filter((s) => s.variant === "normal").length,
    first: dates.length ? new Date(dates[0]).toISOString().slice(0, 10) : null, last: dates.length ? new Date(dates[dates.length - 1]).toISOString().slice(0, 10) : null,
    by_model: group((s) => s.model), by_task: group((s) => s.variant === "code" ? (s.task || "unclassified") : "everyday: " + (s.task || "other")),
  };
}

const table = (title, rows, col) => {
  const hasOut = rows.some((r) => r.median_output_tokens), hasGit = rows.some((r) => r.git_sessions), hasSurv = rows.some((r) => r.surv_n);
  const cols = [[col, (r) => r.key], ["sessions", (r) => String(r.sessions)], ["median time", (r) => fmtDur(r.median_active_s)]];
  if (hasOut) cols.push(["median output", (r) => fmtTok(r.median_output_tokens)]);
  if (hasGit) cols.push(["git-checked", (r) => String(r.git_sessions)], ["committed", (r) => (r.git_sessions ? pct(r.committed, r.git_sessions) : "-")]);
  if (hasSurv) cols.push(["still there 7d+", (r) => (r.surv_n ? `${pct(r.surv_yes, r.surv_n)} of ${r.surv_n}` : "-")]);
  const head = cols.map((c) => c[0]), body = rows.map((r) => cols.map((c) => c[1](r)));
  const w = head.map((h, i) => Math.max(h.length, ...body.map((b) => b[i].length)));
  const line = (c) => c.map((x, i) => (i ? x.padStart(w[i]) : x.padEnd(w[i]))).join("  ");
  return [title, line(head), line(w.map((n) => "-".repeat(n))), ...body.map(line)].join("\n");
};

export function renderReport(sum, skipped) {
  if (!sum.sessions) return "No sessions found to report on.";
  const sk = Object.entries(skipped).map(([k, v]) => `${v} ${k}`).join(", ");
  return [
    `${sum.sessions} sessions, ${sum.first} to ${sum.last}: ${sum.code} in git repositories, ${sum.normal} elsewhere.` + (sk ? ` Skipped: ${sk}.` : ""),
    "", table("By model", sum.by_model, "model"), "", table("By task type (guessed from the first prompt, locally)", sum.by_task, "task"), "",
    ...(sum.code ? ["'committed' = sessions in a git repo where you authored a commit between the session start and 30 minutes after its end. It is a lower bound on", "success (work that landed), not a quality score. 'still there 7d+' = of the committed sessions old enough and checkable, how many have their commits on your", "main line, not reverted and not nearly all removed (squash-merged, unmerged or unmeasurable work is left out, never counted as lost)."] : []),
    "Nothing was sent anywhere: this report was computed on this machine.",
  ].join("\n");
}

// Local-only summary so `ondorio preflight` can show what worked in the user's own sessions. Aggregates only; never uploaded.
export function buildHistory(sessions) {
  const m = new Map();
  for (const s of sessions) { const k = [s.harness || "claude-code", s.variant, s.task || "other", s.model].join("\t"); (m.get(k) || m.set(k, []).get(k)).push(s); }
  return [...m].map(([k, a]) => {
    const [harness, variant, task, model] = k.split("\t"), g = a.filter((x) => x.variant === "code" && x.git?.isRepo);
    return { harness, variant, task, model, n: a.length, git_n: g.length, committed: g.filter((x) => x.git.commits > 0).length,
      surv_n: g.filter((x) => x.surv?.survived_7d !== undefined).length, surv_yes: g.filter((x) => x.surv?.survived_7d === true).length,
      med_active_s: median(a.map((x) => x.active).filter((v) => v >= 10)), med_out: median(a.map((x) => x.tok.out).filter((v) => v > 0)) };
  });
}
export const HISTORY = () => path.join(path.dirname(STATE()), "history.json");
export function saveHistory(rows, harnesses) {
  let old = []; try { old = JSON.parse(fs.readFileSync(HISTORY(), "utf8")).rows || []; } catch { /* first run */ }
  const keep = old.filter((r) => !harnesses.includes(r.harness));
  fs.mkdirSync(path.dirname(HISTORY()), { recursive: true });
  fs.writeFileSync(HISTORY(), JSON.stringify({ v: 1, built: new Date().toISOString(), rows: [...keep, ...rows] }) + "\n", { mode: 0o600 });
}

const ask = (q) => new Promise((res) => { const rl = readline.createInterface({ input: process.stdin, output: process.stderr }); rl.question(q, (a) => { rl.close(); res(a.trim()); }); });
const STATE = () => path.join(process.env.XDG_CONFIG_HOME || path.join(os.homedir(), ".config"), "ondorio", "import-state.json");

const pickSignals = (o) => Object.fromEntries(Object.entries(o || {}).filter(([k]) => !NEW_OUTCOME_FIELDS.includes(k)));
// What git can show about a session that committed: always `committed`, plus survival/rewrite when checkable (see survivalEvidence).
export const outcomeFor = (s) => ({ source: "client", committed: true, ...(s.surv || {}) });
// only the two results decide whether an update is due, so the added detail does not resend everything sent earlier
const evKey = (s) => JSON.stringify({ survived_7d: s.surv?.survived_7d, rewritten: s.surv?.rewritten });
export const autonomyOf = (n) => (n >= 6 ? "interactive" : n >= 2 ? "guided" : n === 1 ? "one-shot" : undefined);
// ONDORIO_REPO_SALT: a secret a team shares, so its members' hashes of one repository match. It is only ever used here, as the
// HMAC key: never sent or saved. Without it, the salt is this machine's own.
export const teamSalt = () => process.env.ONDORIO_REPO_SALT?.trim() || undefined;
export const repoDigest = (url, salt) => createHmac("sha256", teamSalt() || salt).update(url).digest("hex").slice(0, 32);
export function buildCard(s, salt) {
  const counted = s.tok.in + s.tok.out + s.tok.cached > 0;
  const base = { v: 2, variant: s.variant, task_type: s.task || "other", model: s.model, harness: s.harness || "claude-code", tokens: counted && s.scope ? { ...s.tok, scope: s.scope } : s.tok, measured: counted ? ["tokens"] : [],
    occurred_at: new Date(Math.floor(s.start / 86400000) * 86400000).toISOString(), self_outcome: "unknown", client_version: VERSION, ...s.observed };
  if (s.active >= 10) { base.duration_s = Math.min(s.active, 30 * 86400); base.measured.push("duration"); }
  const lvl = autonomyOf(s.userMsgs);
  if (s.variant !== "code") { if (lvl) base.scope = { autonomy: lvl }; return base; } // everyday sessions: enums and numbers only, no repo, nothing to verify against git
  const card = base;
  if (s.git.remote && salt) Object.assign(card, { repo_hash: repoDigest(s.git.remote, salt), repo_hash_scheme: HASH_SCHEME, salt_scope: teamSalt() ? "team" : "device" }); // no salt = anonymous: no repository hash
  if (s.git.commits) { card.self_outcome = "success"; if (s.git.scope?.files) { card.scope = s.git.scope; card.size_source = "git"; } }
  if (!card.scope) card.size = sizeFromTokens(s.tok.out);
  if (lvl) card.scope = { ...(card.scope || {}), autonomy: lvl };
  const g = s.signals, tags = [];
  if (g?.plan) tags.push("plan-first");
  if (g?.testFirst) tags.push("tests-first");
  if (g?.sub) tags.push("subagents");
  if (g?.readFirst) tags.push("read-before-edit");
  if (tags.length) card.approach = tags;
  return card;
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const CHUNK = 25;
const isLocal = (api) => /^https?:\/\/(localhost|127\.0\.0\.1)(:\d+)?$/.test(api);
const fmtEta = (n, gapMs) => { const m = Math.round((n * gapMs) / 60000); return m < 90 ? `${m} min` : `${(m / 60).toFixed(1)} h`; };

// Send with retries: a network blip or deploy must not lose progress; a 429 waits and retries the same card.
async function sendCard(deps, card, key, gapMs) {
  for (let tries = 0; ; tries++) {
    try { return await deps.http("POST", "/v1/receipts", card, key); }
    catch (e) {
      if (e.status === 429 && tries < 12) { console.error("Rate limited; waiting 10 minutes (Ctrl-C is safe: re-run to resume)."); await sleep(isLocal(deps.api) && gapMs < 1000 ? 100 : 600000); continue; }
      if (!e.status && tries < 40) { console.error("Network error, retrying in 30s: " + (e.message || e)); await sleep(isLocal(deps.api) && gapMs < 1000 ? 100 : 30000); continue; }
      throw e;
    }
  }
}

async function retryNet(deps, fn, gapMs) {
  for (let tries = 0; ; tries++) {
    try { return await fn(); }
    catch (e) {
      if (!e.status && tries < 40) { console.error("Network error, retrying in 30s: " + (e.message || e)); await sleep(isLocal(deps.api) && gapMs < 1000 ? 100 : 30000); continue; }
      throw e;
    }
  }
}

// deps: { device(), http(method, path, body, key), api }. Returns the process exit code.
export async function run({ opt, rest, deps, out }) {
  const flag = (k) => rest.includes("--" + k);
  const since = opt("since") ? Date.parse(opt("since")) : 0;
  if (opt("since") && !since) { console.error("ondorio: --since needs a date like 2026-01-31"); return 2; }
  const exclude = rest.filter((x) => x.startsWith("--exclude=")).map((x) => x.slice(10)).filter(Boolean);
  const source = (rest.find((x) => x.startsWith("--source=")) || "--source=all").slice(9);
  if (!["all", "claude", "codex"].includes(source)) { console.error("ondorio: --source must be all, claude or codex"); return 2; }
  const chatgpt = opt("chatgpt");
  if (rest.includes("--chatgpt") && !chatgpt) { console.error("ondorio: --chatgpt needs a path: --chatgpt=export.zip (or an unzipped folder, or conversations.json)"); return 2; }
  const cg = chatgpt ? scanChatgpt(chatgpt.replace(/^~(?=\/)/, os.homedir()), { since, exclude }) : null;
  if (cg?.error) { console.error("ondorio: " + cg.error); return 2; }
  const { sessions, skipped, missing } = cg || await scan({ since, exclude, source });
  if (missing) { out("No session logs found (looked in ~/.claude/projects and ~/.codex/sessions). This command reads Claude Code and Codex logs; for ChatGPT or Claude chat, use the connector: https://ondorio.com/connect"); return 0; }
  const sum = summarize(sessions);
  const scanned = chatgpt ? ["chatgpt"] : source === "claude" ? ["claude-code"] : source === "codex" ? ["codex"] : ["claude-code", "codex"];
  if (!flag("no-history")) { try { saveHistory(buildHistory(sessions), scanned); } catch { /* best effort */ } }
  if (flag("json")) out(JSON.stringify({ ...sum, skipped }, null, 2)); else out(renderReport(sum, skipped));
  if (!flag("contribute")) {
    if (!flag("json")) out("\nA local summary was saved (not uploaded) so `npx ondorio preflight <task_type>` can show what worked in your own history. Skip it with --no-history.");
    if (!flag("json")) out("\nWant this to help others choose models? `npx ondorio import --contribute` shows exactly what would be sent and asks first.");
    return 0;
  }

  const state = readState();
  const fresh = sessions.filter((s) => !state.sessions[s.sid]);
  const isOther = (s) => (s.variant === "code" ? !s.task : s.task === "other");
  // newest first: when a budget runs out, the freshest sessions are the ones already sent (they say the most about today's models)
  const eligible = (flag("include-other") ? fresh : fresh.filter((s) => !isOther(s))).sort((a, b) => b.start - a.start);
  const codeN = eligible.filter((s) => s.variant === "code").length, everydayN = eligible.length - codeN;
  const otherN = fresh.length - eligible.length;
  const all = flag("all");
  const anon = !(await deps.device()).key && !(readState().device);
  const MAX = anon ? 1000 : 300; // without --all: one run up to the server's import budget (300 per hour per device; 1000 per day when anonymous)
  const perHour = Math.min(300, Math.max(1, Number(opt("per-hour")) || 300)); // only used if the server has no batch endpoint
  const gapMs = isLocal(deps.api) && opt("gap-ms") !== undefined ? Number(opt("gap-ms")) : Math.ceil(3600 / perHour) * 1000;
  let batch = all ? eligible : eligible.slice(0, MAX);
  // sessions already sent earlier whose git evidence has grown since (survived a week, rewritten share): send just the new signals
  const upgrades = sessions.filter((s) => state.sessions[s.sid]?.receipt_id && s.git?.commits && s.surv && Object.keys(s.surv).length && state.sessions[s.sid].ev !== evKey(s));
  console.error(`\nContribution: ${eligible.length} sessions can be sent as anonymous cards.`);
  console.error(`  already sent earlier: ${sessions.length - fresh.length}`);
  console.error(`  coding sessions (in a git repo, outcome checked from git): ${codeN}`);
  console.error(`  everyday sessions (no git repo; task type only, outcome unknown, no weight): ${everydayN}`);
  if (otherN) console.error(`  not sent: ${otherN} whose task type could not be told from the first prompt (they answer nothing for others; add --include-other to send them anyway)`);
  if (upgrades.length) console.error(`  outcome updates for sessions you sent earlier: ${upgrades.length} (whether the commits were still on your main line, not reverted or removed, a week or more later, and how much was rewritten: both read from git, no code or names)`);
  if (!batch.length && !upgrades.length) return 0;
  if (batch.length) console.error("Example card (this is the whole payload shape; every card looks like this):\n" + JSON.stringify({ ...buildCard(batch[0], anon ? undefined : "preview"), ...pendingCounts(deps.api, { imports: false }) }, null, 2));
  if (upgrades.length) console.error("Example outcome update:\n" + JSON.stringify({ receipt_id: "rc_…", source: "client", ...upgrades[0].surv }, null, 2));
  console.error("\nSent: coding or everyday, task type, model, tool (claude-code, codex or chatgpt), the model name and tool version as the session log records them, token counts, active time (gaps over 10 minutes left out), day of the session, size/scope buckets (files, lines, parts of the system), how interactive it was (from your message count), approach tags (plan first, tests first, subagents, read before edit), a self-outcome (\"success\" if the session has commits, else \"unknown\"), a salted hash of the git remote (coding sessions, only with a device key), whether work landed, and for older coding work whether it was still on the main line, not reverted or removed, a week later, how that was determined, the share of added lines gone by then, how many other commits the repository got that week and what share was rewritten within two weeks; also this client's version, how much of the input was written to the cache, whether subagents are in the token count, who set the size and which repository hash scheme and salt kind were used. If cards were lost or you declined to send some earlier, their number goes with one card.\nNever sent: prompts, names of people or companies, file or project names, repo names, branch names, commit messages, code, anything you typed. Imported cards are labeled as imported history and count at the lowest weight until git evidence confirms the work.");
  if (all && batch.length > MAX) console.error(`\n--all: ${batch.length} cards, sent in batches of ${CHUNK}. The server accepts ${anon ? "1000 anonymous imported cards per day" : `${MAX} imported cards per hour per device`}, newest first, so this will pause and resume by itself; Ctrl-C is safe and re-running resumes where it stopped.`);
  else if (eligible.length > MAX) console.error(`\nThis run sends the first ${MAX} (the server's hourly import budget). Use --all to send everything (it waits for the budget), or re-run in an hour.`);
  if (!flag("yes")) {
    const a = await ask(`Send ${batch.length} cards${upgrades.length ? ` and ${upgrades.length} outcome updates` : ""} to ${deps.api}? [y/N] `);
    if (!/^y(es)?$/i.test(a)) {
      if (batch.length) noteImportDeclined(deps.api, batch.length);
      console.error("Nothing sent." + (batch.length ? ` The number of cards you declined (${batch.length}) is kept on this machine and goes out only as that one number, inside a card you later choose to send. \`npx ondorio decline --clear\` forgets it.` : ""));
      return 0;
    }
  }
  if (batch.length) clearDeclined(deps.api, true); // these are being sent after all
  // an earlier import on this machine keeps its device and salt in the shared state file: reuse them so repeated runs look like one contributor
  const device = state.device && state.salt ? { key: state.device, salt: state.salt } : await deps.device();
  if (!state.device && device.key && !device.fromEnv) { state.device = device.key; state.salt = device.salt; writeState(state); }
  let sent = 0, failed = 0, useBatch = true, compat = false;
  let counts = pendingCounts(deps.api); // go with the first card that is stored
  const cardFor = (s, first) => { const c = { ...buildCard(s, device.salt), ...(first ? counts : {}) }; return compat ? withoutNewFields(c) : c; };
  const stored = () => { if (!compat) countsSent(deps.api, counts); counts = {}; };
  for (let i = 0; i < batch.length;) {
    const chunk = batch.slice(i, i + CHUNK);
    if (useBatch) {
      const items = chunk.map((s, k) => { const it = { card: cardFor(s, k === 0) }; if (s.git.commits) it.outcome = compat ? { source: "client", committed: true, ...pickSignals(s.surv) } : outcomeFor(s); return it; });
      let r;
      try { r = await retryNet(deps, () => deps.http("POST", "/v1/receipts/batch", { items }, device.key), gapMs); }
      catch (e) {
        if (e.status === 404 || e.status === 405) { useBatch = false; console.error("This server has no batch endpoint: sending one session at a time."); continue; }
        if (!compat && rejectsNewFields(e, [...NEW_CARD_FIELDS, ...NEW_OUTCOME_FIELDS])) { compat = true; continue; } // an older server: send the cards without the new fields
        console.error("batch failed:", e.message); failed += chunk.length; break;
      }
      let wait = 0, done = 0;
      r.results.forEach((x, k) => {
        const s = chunk[k];
        if (x.status === "stored") { if (k === 0) stored(); state.sessions[s.sid] = { receipt_id: x.receipt_id, outcome: x.outcome, ev: evKey(s), ...(x.receipt_token ? { token: x.receipt_token } : {}) }; sent++; done++; }
        else if (x.status === "rejected") { state.sessions[s.sid] = { error: x.error }; failed++; done++; console.error("rejected:", x.error); }
        else wait = Math.max(wait, x.retry_after_s || 3600); // deferred: not stored, retry later
      });
      writeState(state);
      const left = chunk.length - done;
      if (all) console.error(`sent ${sent}/${batch.length}`);
      if (left) {
        if (!all) { console.error(`The server's hourly import budget is used up; ${left} cards were not sent. Re-run later (sent ones are skipped).`); break; }
        console.error(`Hourly import budget used; waiting ${Math.ceil(Math.min(wait, 3600) / 60)} min, then continuing (Ctrl-C is safe; re-run resumes).`);
        await sleep(isLocal(deps.api) && gapMs < 1000 ? 100 : Math.min(wait, 3600) * 1000);
        batch = batch.filter((s) => !state.sessions[s.sid]); i = 0; // the deferred ones are retried
        continue;
      }
      i += chunk.length;
      continue;
    }
    // fallback: one request per session
    for (const s of chunk) {
      try {
        let r;
        try { r = await sendCard(deps, cardFor(s, true), device.key, gapMs); }
        catch (e) { if (compat || !rejectsNewFields(e, NEW_CARD_FIELDS)) throw e; compat = true; r = await sendCard(deps, cardFor(s, true), device.key, gapMs); }
        stored();
        state.sessions[s.sid] = { receipt_id: r.receipt_id, ...(r.receipt_token ? { token: r.receipt_token } : {}) };
        if (s.git.commits) { try { await postOutcome(deps.http, { receipt_id: r.receipt_id, ...(device.key ? {} : { receipt_token: r.receipt_token }), ...outcomeFor(s) }, device.key); state.sessions[s.sid].outcome = 200; state.sessions[s.sid].ev = evKey(s); } catch { /* a later run retries */ } }
        sent++; writeState(state);
      } catch (e) { console.error("rejected:", e.message); failed++; state.sessions[s.sid] = { error: e.status || 1 }; writeState(state); }
      if (gapMs > 0) await sleep(gapMs);
    }
    i += chunk.length;
  }
  let updated = 0, updateFailed = 0;
  for (const s of upgrades) {
    const st = state.sessions[s.sid];
    try { await postOutcome(deps.http, { receipt_id: st.receipt_id, source: "client", ...(device.key ? {} : { receipt_token: st.token }), ...s.surv }, device.key); st.ev = evKey(s); updated++; writeState(state); }
    catch (e) { updateFailed++; console.error("outcome update failed:", e.message || e); if (e.status === 404 || e.status === 403) { st.ev = evKey(s); writeState(state); } }
    await sleep(isLocal(deps.api) && gapMs < 1000 ? 5 : 1100); // POST /v1/outcomes allows about one request a second
  }
  out(JSON.stringify({ contributed: sent, failed, ...(upgrades.length ? { updated, update_failed: updateFailed } : {}) }));
  return 0;
}

function readState() { try { const j = JSON.parse(fs.readFileSync(STATE(), "utf8")); return { ...j, sessions: j.sessions || {} }; } catch { return { sessions: {} }; } }
function writeState(s) { fs.mkdirSync(path.dirname(STATE()), { recursive: true }); fs.writeFileSync(STATE(), JSON.stringify(s, null, 2) + "\n", { mode: 0o600 }); }
