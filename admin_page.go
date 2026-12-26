package main

// The admin page: one self-contained HTML document, all dynamic text set via textContent (never innerHTML).
// {{NONCE}} is replaced per response so the CSP can forbid every other script and style.
// Five pages share one header, one range control (1 h to all time, default 24 h) and one mode control:
//
//	Overview       today at a glance: what needs attention, headline usage and data KPIs, activity, closest results
//	Growth         who joins and stays: new devices, activation, active devices, funnel, channels
//	Results        what the data says: publication, classes, models, stacks, outcomes and backlog, data quality, trust
//	Agents & API   how agents use it: MCP tools, answer quality (data vs none), new capabilities, endpoints
//	Traffic        technical: requests, errors, latency, clients
const adminHTML = `<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex,nofollow,noarchive"><title>Ondorio admin</title>
<link rel="stylesheet" href="/tokens.css">
<style nonce="{{NONCE}}">
:root{--panel:var(--surface-1);--panel2:var(--surface-2);--line:var(--border);--dim:var(--text-muted);--blue:var(--info);--yellow:var(--warn);--red:var(--danger);--violet:var(--c4)}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--text);font:14px/1.45 system-ui,-apple-system,sans-serif}
main{max-width:1320px;margin:0 auto;padding:0 20px 60px}h1{font-size:18px;margin:0;white-space:nowrap}h2{font-size:12px;margin:0 0 10px;color:var(--dim);text-transform:uppercase;letter-spacing:.05em;font-weight:600}
h3.sec{font-size:15px;margin:26px 0 10px;color:var(--text);display:flex;align-items:baseline;gap:10px}h3.sec small{font-size:12px;font-weight:400;color:var(--dim)}
input,select,button{font:inherit;color:inherit;background:var(--panel2);border:1px solid var(--line);border-radius:8px;padding:6px 10px;min-width:0}
button{cursor:pointer}button:hover{border-color:var(--border-strong)}button.on,button.primary{background:var(--accent);color:var(--on-accent);border-color:var(--accent);font-weight:650}
button:focus-visible,input:focus-visible,select:focus-visible{outline:2px solid var(--blue);outline-offset:1px}
.head{position:sticky;top:0;z-index:5;background:color-mix(in srgb,var(--bg) 94%,transparent);backdrop-filter:blur(6px);padding:14px 0 10px;border-bottom:1px solid var(--line);margin-bottom:16px}
.top{display:flex;align-items:center;gap:14px;flex-wrap:wrap}.top .sp{flex:1}.tabs,.pills{display:flex;gap:4px;flex-wrap:wrap}.tabs button{padding:6px 14px}
.bar{display:flex;flex-wrap:wrap;gap:10px 14px;align-items:end;margin-top:10px}.bar .lbl{font-size:11px;color:var(--dim);display:block;margin-bottom:3px;text-transform:uppercase;letter-spacing:.04em}
label.f{display:grid;gap:3px;font-size:11px;color:var(--dim);text-transform:uppercase;letter-spacing:.04em}label.f select,label.f input{text-transform:none;letter-spacing:0;font-size:13px}
.note{color:var(--dim);font-size:12px;margin:6px 0}.sub{color:var(--dim);font-size:12px;margin-top:8px}
.grid{display:grid;gap:12px}.mt{margin-top:12px}.bar.nomt{margin:0}.kpis{grid-template-columns:repeat(auto-fit,minmax(170px,1fr))}.two{grid-template-columns:repeat(auto-fit,minmax(min(420px,100%),1fr))}.three{grid-template-columns:repeat(auto-fit,minmax(min(300px,100%),1fr))}
.card{background:var(--panel);border:1px solid var(--line);border-radius:12px;padding:14px;min-width:0;overflow:auto}.kpi .v{font-size:25px;font-weight:700;margin:2px 0;line-height:1.15}.kpi .d{color:var(--dim);font-size:12px}
table{width:100%;border-collapse:collapse;font-size:13px}th,td{text-align:left;padding:5px 8px;border-bottom:1px solid var(--line);white-space:nowrap}th{color:var(--dim);font-weight:500;font-size:12px}tr:last-child td{border-bottom:0}.n{text-align:right;font-variant-numeric:tabular-nums}td.k{max-width:240px;overflow:hidden;text-overflow:ellipsis}
.tag{padding:1px 8px;border-radius:999px;font-size:11px;background:var(--panel2);white-space:nowrap}.good{color:var(--accent)}.warn{color:var(--yellow)}.bad{color:var(--red)}.dim{color:var(--dim)}
.tag.good,.tag.warn,.tag.bad{border:1px solid currentColor}
svg.chart{width:100%;height:auto}svg text{fill:var(--dim);font-size:10px}.legend{display:flex;gap:12px;font-size:12px;color:var(--dim);margin-bottom:4px;flex-wrap:wrap}.legend i{display:inline-block;width:10px;height:10px;border-radius:2px;margin-right:4px}
.banner{border:1px solid var(--red);border-radius:10px;padding:10px 14px;margin-bottom:12px}.login{max-width:340px;margin:12vh auto;display:grid;gap:10px}.err{color:var(--red);min-height:18px}.empty{color:var(--dim);padding:8px 0}
.funnel{display:grid;gap:8px}.fr{display:grid;grid-template-columns:150px 1fr 120px;gap:10px;align-items:center;font-size:13px}.fr .bar2{height:14px;background:var(--panel2);border-radius:7px;overflow:hidden}.fr .bar2 i{display:block;height:100%;background:var(--accent);border-radius:7px;min-width:2px}.fr .c{text-align:right;font-variant-numeric:tabular-nums}.fr .c small{color:var(--dim);display:block;font-size:11px}
.meter{height:6px;background:var(--panel2);border-radius:3px;overflow:hidden;min-width:70px}.meter i{display:block;height:100%;background:var(--yellow)}
@media (max-width:720px){main{padding:0 12px 40px}.fr{grid-template-columns:96px 1fr 84px}h1{font-size:16px}.head{position:static;padding-top:10px}.kpis{grid-template-columns:repeat(2,minmax(0,1fr))}.kpi .v{font-size:20px}.kpi .d{font-size:11px}.card{padding:12px}.top .sp{display:none}.tabs button,.pills button{padding:5px 10px}.bar{gap:8px 12px}.bar .bar.nomt{width:100%}}
[hidden]{display:none!important}
.skel{height:84px;border-radius:12px;background:linear-gradient(90deg,var(--panel),var(--panel2),var(--panel));background-size:200% 100%;animation:sk 1.2s linear infinite}@keyframes sk{to{background-position:-200% 0}}
.skel.tall{height:220px}#content.loading{opacity:.55;transition:opacity .15s}
@media (prefers-reduced-motion:reduce){.skel{animation:none}#content.loading{transition:none}}
.attn.ok{border-color:var(--line)}.attn.ok h2{color:var(--dim);margin-bottom:2px}.attn.ok .note{margin:0}.attn{border:1px solid var(--yellow);border-radius:12px;padding:10px 14px;margin-bottom:14px;background:var(--panel)}.attn h2{color:var(--yellow);margin-bottom:6px}.attn ul{list-style:none;margin:0;padding:0;display:grid;gap:6px}.attn a{color:var(--text)}.attn .tag{margin-right:6px}
.sortb{background:none;border:0;padding:0;color:inherit;font:inherit;cursor:pointer;border-radius:4px}.sortb:hover{color:var(--text)}.more{margin-top:8px}
td:first-child,th:first-child{position:sticky;left:0;background:var(--panel)}
.chartw{position:relative}.tip{position:absolute;top:6px;z-index:3;background:var(--panel2);border:1px solid var(--line);border-radius:8px;padding:6px 9px;font-size:12px;pointer-events:none;white-space:nowrap}.tip b{display:block;margin-bottom:2px;font-weight:600}.tip i{display:inline-block;width:8px;height:8px;border-radius:2px;margin-right:5px}
button.lg{display:inline-flex;align-items:center;gap:5px;background:none;border:1px solid transparent;color:var(--dim);padding:2px 8px;font-size:12px}button.lg[aria-pressed=false]{opacity:.45;text-decoration:line-through}button.lg i{display:inline-block;width:10px;height:10px;border-radius:2px}
.delta{font-size:12px;color:var(--dim);margin-top:2px}svg.spark{width:100%;max-width:140px;height:26px;margin-top:6px;display:block}
.morefilters>summary{cursor:pointer;border:1px solid var(--line);border-radius:8px;padding:6px 10px;list-style:none;background:var(--panel2);font-size:13px}.morefilters>summary::-webkit-details-marker{display:none}.morefilters[open]>summary{border-color:var(--border-strong)}.morefilters .bar{margin-top:10px}
.pw{display:flex;gap:6px}.pw input{flex:1}.banner button{margin-left:10px}
</style></head><body><main id="app"></main>
<script nonce="{{NONCE}}">
"use strict";
const root = document.getElementById("app");
const st = { tab: "overview", range: "24h", variant: "", from: "", to: "", interval: "", route: "", method: "", status: "", audience: "", live: "" };
let timer = null, chrome = null, content = null, seq = 0, signedIn = false;
// the view lives in the URL (?tab=traffic&range=7d&status=5xx) so a refresh keeps it and a view can be shared or bookmarked
const URLKEYS = ["tab", "range", "variant", "from", "to", "interval", "route", "method", "status", "audience", "live"];
(function(){ const q = new URLSearchParams(location.search); for(const k of URLKEYS) if(q.has(k)) st[k] = q.get(k); if(st.tab === "product") st.tab = "results"; if(!["overview", "growth", "results", "agents", "traffic"].includes(st.tab)) st.tab = "overview"; if(!["1h", "6h", "24h", "7d", "30d", "90d", "all"].includes(st.range)) st.range = "24h"; })();
function urlFor(over){ const o = Object.assign({}, st, over || {}), q = new URLSearchParams(); for(const k of URLKEYS){ const v = o[k]; if(v && !(k === "tab" && v === "overview") && !(k === "range" && v === "24h")) q.set(k, v); } const t = q.toString(); return location.pathname + (t ? "?" + t : ""); }
const writeUrl = () => history.replaceState(null, "", urlFor());
function h(tag, attrs){ const el = document.createElement(tag);
  for(const [k, v] of Object.entries(attrs || {})){ if(v === false || v == null) continue; if(k === "class") el.className = v; else if(k === "css") Object.assign(el.style, v); else if(k.startsWith("on")) el.addEventListener(k.slice(2), v); else el.setAttribute(k, v === true ? "" : v); }
  for(const kid of [].slice.call(arguments, 2).flat()){ if(kid == null || kid === false) continue; el.append(kid.nodeType ? kid : document.createTextNode(String(kid))); } return el; }
// colour-blind-safe series colours (Okabe-Ito, lightened for the dark background); lines also differ by dash pattern, so colour is never the only cue
// colour-blind-safe on dark; the light set keeps the same hues but darker so lines and text stay readable on white
const PAL = matchMedia("(prefers-color-scheme: light)").matches ? { blue: "#0072b2", green: "#00806a", yellow: "#a68a00", red: "#c4501a", purple: "#a8467f", grey: "#5f6b77" } : { blue: "#56b4e9", green: "#2fbf94", yellow: "#f0e442", red: "#e8743b", purple: "#cc79a7", grey: "#9aa5b1" }, DASH = ["", "7 3", "2 3", "8 3 2 3", "", "7 3"];
const NS = "http://www.w3.org/2000/svg";
function sv(tag, attrs, text){ const el = document.createElementNS(NS, tag); for(const [k, v] of Object.entries(attrs || {})) el.setAttribute(k, v); if(text != null) el.textContent = text; return el; }
const num = n => (n == null ? 0 : n).toLocaleString("en-US");
const ms = n => n == null ? "-" : n >= 1000 ? (n / 1000).toFixed(2) + " s" : Math.round(n) + " ms";
const pct = n => n == null ? "-" : n + "%";
const ratio = (a, b) => b ? Math.round(a * 100 / b) + "%" : "-";
const bytes = n => n > 1e9 ? (n / 1e9).toFixed(2) + " GB" : n > 1e6 ? (n / 1e6).toFixed(1) + " MB" : n > 1e3 ? (n / 1e3).toFixed(1) + " KB" : n + " B";
const ago = iso => { if(!iso) return "never"; const m = Math.round((Date.now() - new Date(iso)) / 60000); return m < 1 ? "just now" : m < 90 ? m + " min ago" : m < 2880 ? Math.round(m / 60) + " h ago" : Math.round(m / 1440) + " days ago"; };
const fmtTs = t => t ? new Date(t * 1000).toISOString().slice(0, 16).replace("T", " ") : "-";
// the traffic status filter takes classes, so an exact code maps to the class that contains it
const statusFilter = k => k === "0" ? "aborted" : k === "404" ? "404" : ["400", "401", "403", "405", "413", "429"].includes(k) ? "reject" : k[0] + "xx";
const modeName = v => v === "code" ? "Code" : v === "normal" ? "Normal" : v;
async function api(path, q){ const u = new URL(path, location.origin); for(const [k, v] of Object.entries(q || {})) if(v) u.searchParams.set(k, v);
  const r = await fetch(u, { credentials: "same-origin" }); if(r.status === 401) throw Object.assign(new Error("auth"), { auth: true });
  if(!r.ok) throw new Error("HTTP " + r.status); signedIn = true; return r.json(); }

// the traffic API keeps 90 days; "all" means everything it has
const trafficRange = () => st.range === "all" ? "90d" : st.range;
const trafficQuery = () => ({ range: trafficRange() });
const fullTrafficQuery = () => ({ range: st.from && st.to ? "" : trafficRange(), from: st.from, to: st.to, interval: st.interval, route: st.route, method: st.method, status: st.status, audience: st.audience });
const productQuery = () => ({ range: st.range, variant: st.variant });

function card(title){ return h("div", { class: "card" }, title ? h("h2", {}, title) : null, [].slice.call(arguments, 1)); }
const sec = (title, hint) => h("h3", { class: "sec" }, title, hint ? h("small", {}, hint) : null);
const kp = (l, v, s, ...extra) => h("div", { class: "card kpi" }, h("h2", {}, l), h("div", { class: "v" }, v), h("div", { class: "d" }, s || ""), ...extra);
// change versus the previous period of equal length, and a small trend line (decorative: the numbers are in the card)
const PERIOD = { "1h": "hour", "6h": "6 h", "24h": "24 h", "7d": "7 days", "30d": "30 days", "90d": "90 days" };
const delta = (cur, prev) => { if(prev == null || !(prev > 0) || !PERIOD[st.range]) return null; const p = Math.round((cur - prev) * 100 / prev); return h("div", { class: "delta" }, (p > 0 ? "+" : "") + p + "% vs prior " + PERIOD[st.range]); };
function spark(vals){ if(!vals || vals.length < 2 || !vals.some(v => v > 0)) return null; const W = 120, H = 26, max = Math.max(1, ...vals);
  const svg = sv("svg", { class: "spark", viewBox: "0 0 " + W + " " + H, "aria-hidden": "true" }); svg.append(sv("polyline", { points: vals.map((v, i) => (1 + i * (W - 2) / (vals.length - 1)).toFixed(1) + "," + (H - 2 - (H - 4) * v / max).toFixed(1)).join(" "), fill: "none", stroke: PAL.blue, "stroke-width": 1.6, "stroke-linejoin": "round" })); return svg; }
// Tables sort by clicking a header (columns with a field or a v() value), show the first 10 rows, and expand with "Show all".
function table(cols, rows, empty, limit){ if(!rows || !rows.length) return h("div", { class: "empty" }, empty || "No data in this range.");
  const LIM = limit || 10; let sk = null, dir = 1, all = false, refocus = -1; const host = h("div", {});
  const val = (c, r) => c.v ? c.v(r) : r[c.f];
  const cell = (c, r) => h("td", { class: (c.n ? "n " : "") + (c.k ? "k" : ""), title: c.k ? String(r[c.f] ?? "") : null }, c.r ? c.r(r) : c.n ? num(r[c.f]) : (r[c.f] ?? "-"));
  const draw = () => { const data = rows.slice();
    if(sk != null){ const c = cols[sk]; data.sort((x, y) => { const a = val(c, x), b = val(c, y); if(a == null && b == null) return 0; if(a == null) return 1; if(b == null) return -1; return (typeof a === "number" && typeof b === "number" ? a - b : String(a).localeCompare(String(b))) * dir; }); }
    const shown = all ? data : data.slice(0, LIM);
    const ths = cols.map((c, i) => { const can = !!(c.f || c.v), cls = c.n ? "n" : "";
      return h("th", { class: cls, "aria-sort": sk === i ? (dir > 0 ? "ascending" : "descending") : null }, can ? h("button", { type: "button", class: "sortb", "data-i": i, onclick: () => { if(sk === i) dir = -dir; else { sk = i; dir = c.n ? -1 : 1; } refocus = i; draw(); } }, c.l + (sk === i ? (dir > 0 ? " \u25B2" : " \u25BC") : "")) : c.l); });
    host.replaceChildren(h("table", {}, h("thead", {}, h("tr", {}, ths)), h("tbody", {}, shown.map(r => h("tr", {}, cols.map(c => cell(c, r)))))),
      data.length > LIM ? h("button", { type: "button", class: "more", onclick: () => { all = !all; draw(); } }, all ? "Show top " + LIM : "Show all " + num(data.length)) : null);
    if(refocus >= 0){ const b = host.querySelector('.sortb[data-i="' + refocus + '"]'); if(b) b.focus(); refocus = -1; } };
  draw(); return host; }
function lineChart(series, lines, unit){ const W = 760, H = 210, L = 44, R = 8, T = 16, B = 22; if(!series.length) return h("div", { class: "empty" }, "No data.");
  const hidden = new Set(), wrap = h("div", { class: "chartw" }), svg = sv("svg", { class: "chart", viewBox: "0 0 " + W + " " + H, role: "img" }), tip = h("div", { class: "tip", hidden: true });
  const col = (l, i) => l.c || Object.values(PAL)[i % 6];
  const legend = h("div", { class: "legend" }, lines.map((l, i) => { const b = h("button", { type: "button", class: "lg", "aria-pressed": "true", onclick: () => { hidden.has(l.k) ? hidden.delete(l.k) : hidden.add(l.k); b.setAttribute("aria-pressed", hidden.has(l.k) ? "false" : "true"); draw(); } }, h("i", { css: { background: col(l, i) } }), l.l); return b; }));
  let vis = lines, top = 1, cross = null;
  const x = i => L + (series.length === 1 ? (W - L - R) / 2 : i * (W - L - R) / (series.length - 1)), y = v => T + (H - T - B) * (1 - v / top);
  function draw(){ vis = lines.filter(l => !hidden.has(l.k)); const max = Math.max(1, ...series.flatMap(p => vis.map(l => p[l.k] || 0))); const pw = Math.pow(10, Math.floor(Math.log10(max))); top = Math.ceil(max / pw) * pw;
    svg.replaceChildren();
    for(let i = 0; i <= 4; i++){ const v = top * i / 4; svg.append(sv("line", { x1: L, x2: W - R, y1: y(v), y2: y(v), stroke: "rgba(255,255,255,.07)" }), sv("text", { x: L - 5, y: y(v) + 3, "text-anchor": "end" }, num(Math.round(v * 10) / 10))); }
    if(unit) svg.append(sv("text", { x: L - 5, y: 9, "text-anchor": "end" }, unit));
    const every = Math.max(1, Math.ceil(series.length / 8)); series.forEach((p, i) => { if(i % every === 0) svg.append(sv("text", { x: x(i), y: H - 6, "text-anchor": "middle" }, p.t.slice(5, 16).replace("T", " "))); });
    lines.forEach((l, i) => { if(hidden.has(l.k)) return; const d = DASH[i % 6];
      svg.append(sv("polyline", Object.assign({ points: series.map((p, j) => x(j) + "," + y(p[l.k] || 0)).join(" "), fill: "none", stroke: col(l, i), "stroke-width": 2, "stroke-linejoin": "round" }, d ? { "stroke-dasharray": d } : {})));
      if(series.length <= 60) series.forEach((p, j) => svg.append(sv("circle", { cx: x(j), cy: y(p[l.k] || 0), r: 2.2, fill: col(l, i) }))); });
    cross = sv("line", { x1: 0, x2: 0, y1: T, y2: H - B, stroke: PAL.grey, "stroke-opacity": ".6", "stroke-dasharray": "3 3", visibility: "hidden" }); svg.append(cross);
    const first = vis[0]; if(first){ let pk = 0; series.forEach((p, i) => { if((p[first.k] || 0) > (series[pk][first.k] || 0)) pk = i; }); svg.setAttribute("aria-label", (unit ? unit + ": " : "") + first.l + " peaked at " + num(series[pk][first.k] || 0) + " at " + series[pk].t.replace("T", " ") + ". Hover the chart for exact values."); } else svg.setAttribute("aria-label", "All series hidden"); }
  const at = e => { const b = svg.getBoundingClientRect(); const i = Math.max(0, Math.min(series.length - 1, Math.round(((e.clientX - b.left) / b.width * W - L) / ((W - L - R) / Math.max(1, series.length - 1))))); return { i, b }; };
  svg.addEventListener("pointermove", e => { if(!vis.length) return; const { i, b } = at(e), p = series[i]; cross.setAttribute("x1", x(i)); cross.setAttribute("x2", x(i)); cross.setAttribute("visibility", "visible");
    tip.replaceChildren(h("b", {}, p.t.replace("T", " ")), ...vis.map(l => h("div", {}, h("i", { css: { background: col(l, lines.indexOf(l)) } }), l.l + ": " + num(p[l.k] || 0) + (unit ? " " + unit : ""))));
    tip.hidden = false; const px = x(i) / W * b.width, w = tip.offsetWidth; tip.style.left = Math.max(0, Math.min(b.width - w, px + 12 > b.width - w ? px - w - 12 : px + 12)) + "px"; });
  svg.addEventListener("pointerleave", () => { tip.hidden = true; if(cross) cross.setAttribute("visibility", "hidden"); });
  draw(); wrap.append(svg, tip); return h("div", {}, legend, wrap); }

function login(msg){ clearInterval(timer); seq++; chrome = null; content = null;
  const input = h("input", { type: "password", autocomplete: "current-password", placeholder: "Admin token", required: true, autofocus: true, "aria-label": "Admin token" });
  const err = h("div", { class: "err", role: "alert" }, msg || (signedIn ? "Session expired, sign in again." : "")); signedIn = false;
  const show = h("button", { type: "button", "aria-pressed": "false", onclick: () => { const on = input.type === "password"; input.type = on ? "text" : "password"; show.textContent = on ? "Hide" : "Show"; show.setAttribute("aria-pressed", on ? "true" : "false"); } }, "Show");
  root.replaceChildren(h("form", { class: "login", onsubmit: async e => { e.preventDefault(); err.textContent = "";
    const r = await fetch("/admin/login", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ token: input.value }) });
    input.value = ""; if(r.ok) render(); else err.textContent = r.status === 429 ? "Too many attempts, wait a minute." : "Wrong token."; } },
    h("h1", {}, "Ondorio admin"), h("div", { class: "note" }, "Authorised use only."), h("div", { class: "pw" }, input, show), err, h("button", { class: "primary", type: "submit" }, "Sign in"))); }

// ---------- shared chrome: built once and kept mounted; only the content area below it is re-rendered ----------
const TABS = [["overview", "Overview"], ["growth", "Growth"], ["results", "Results"], ["agents", "Agents & API"], ["traffic", "Traffic"]];
function pillGroup(opts, get, on, label){ const btns = opts.map(([v, l]) => h("button", { onclick: () => on(v) }, l)); const el = h("div", { class: "pills", role: "group", "aria-label": label }, btns);
  return { el, sync(){ const cur = get(); btns.forEach((b, i) => { const sel = opts[i][0] === cur; b.className = sel ? "on" : ""; b.setAttribute("aria-pressed", sel ? "true" : "false"); }); } }; }
function setFilter(k, v){ st[k] = v; if((k === "from" || k === "to") && !(st.from && st.to)) return; render(); }
function trafficFilters(){ const sels = {};
  const mk = (k, label) => { const s = h("select", { onchange: e => setFilter(k, e.target.value) }); sels[k] = s; return h("label", { class: "f" }, label, s); };
  const fill = (k, opts) => { sels[k].replaceChildren(...opts.map(o => { const a = Array.isArray(o) ? o : [o, o]; return h("option", { value: a[0] }, a[1]); })); sels[k].value = String(st[k] || ""); };
  const from = h("input", { type: "date", onchange: e => setFilter("from", e.target.value) }), to = h("input", { type: "date", onchange: e => setFilter("to", e.target.value) });
  const audience = mk("audience", "Audience");
  const summary = h("summary", {}, "More filters"), opened = { done: false };
  const more = h("details", { class: "morefilters" }, summary, h("div", { class: "bar nomt" }, h("label", { class: "f" }, "From (UTC)", from), h("label", { class: "f" }, "To", to), mk("interval", "Interval"), mk("route", "Route"), mk("method", "Method"), mk("status", "Outcome")));
  const clear = h("button", { onclick: () => { for(const k of ["from", "to", "interval", "route", "method", "status", "audience"]) st[k] = ""; render(); } }, "Clear filters");
  const nodes = [audience, more, clear, h("button", { onclick: () => { const u = new URL("/admin/api/traffic.csv", location.origin); for(const [k, v] of Object.entries(fullTrafficQuery())) if(v) u.searchParams.set(k, v); location.href = u; } }, "Export CSV")];
  fill("status", [["", "All"], ["2xx", "2xx OK"], ["3xx", "3xx redirect"], ["reject", "Rejected (400/401/403/405/413/429...)"], ["404", "Not found"], ["4xx", "Other 4xx"], ["5xx", "5xx server error"], ["aborted", "Client aborted"], ["failed", "All failures"]]);
  fill("audience", [["", "Everyone"], ["client", "Ondorio / agent clients"], ["browser", "Browsers"], ["crawler", "Crawlers & monitors"], ["script", "Scripts & unknown"]]);
  fill("interval", [["", "Auto"], ["1m", "1 minute"], ["5m", "5 minutes"], ["15m", "15 minutes"], ["1h", "1 hour"], ["6h", "6 hours"], ["1d", "1 day"]]); fill("route", [["", "All"]]); fill("method", [["", "All"]]);
  return { nodes, sync(){ from.value = st.from; to.value = st.to; for(const k of Object.keys(sels)) sels[k].value = String(st[k] || "");
      const n = (st.from || st.to ? 1 : 0) + ["interval", "route", "method", "status"].filter(k => st[k]).length; summary.textContent = "More filters" + (n ? " (" + n + " active)" : "");
      clear.hidden = !(n || st.audience); if(!opened.done){ opened.done = true; if(n) more.open = true; } },
    options(d){ fill("interval", [["", "Auto (" + d.window.interval + ")"], ["1m", "1 minute"], ["5m", "5 minutes"], ["15m", "15 minutes"], ["1h", "1 hour"], ["6h", "6 hours"], ["1d", "1 day"]]); fill("route", [["", "All"], ...d.facets.routes]); fill("method", [["", "All"], ...d.facets.methods]); } }; }
function buildChrome(){
  const tabBtns = TABS.map(([id]) => h("button", { onclick: () => { st.tab = id; content.replaceChildren(); render(); } }, TABS.find(t => t[0] === id)[1]));
  const range = pillGroup([["1h", "1 h"], ["6h", "6 h"], ["24h", "24 h"], ["7d", "7 days"], ["30d", "30 days"], ["90d", "90 days"], ["all", "All"]], () => st.from && st.to ? "" : st.range, v => { st.range = v; st.from = st.to = ""; render(); }, "Range");
  const mode = pillGroup([["", "Both"], ["code", "Code"], ["normal", "Normal"]], () => st.variant, v => { st.variant = v; render(); }, "Mode");
  const live = h("button", { onclick: () => { st.live = st.live ? "" : "1"; render(); }, title: "Reload the current page every 30 seconds" }, "Auto-refresh: off");
  const modeBox = h("div", {}, h("span", { class: "lbl" }, "Mode"), mode.el), tf = trafficFilters(), trafficBar = h("div", { class: "bar nomt" }, tf.nodes), subEl = h("div", { class: "sub", "aria-live": "polite" });
  const el = h("header", { class: "head" },
    h("div", { class: "top" }, h("h1", {}, "Ondorio admin"), h("nav", { class: "tabs", "aria-label": "Sections" }, tabBtns), h("div", { class: "sp" }),
      live, h("button", { onclick: async () => { await fetch("/admin/logout", { method: "POST", credentials: "same-origin" }); signedIn = false; login(); } }, "Sign out")),
    h("div", { class: "bar" }, h("div", {}, h("span", { class: "lbl" }, "Range"), range.el), modeBox, trafficBar), subEl);
  content = h("div", { id: "content" }); root.replaceChildren(el, content); chrome = { tabBtns, range, mode, modeBox, trafficBar, subEl, tf, live }; }
function syncChrome(){ chrome.tabBtns.forEach((b, i) => { const on = TABS[i][0] === st.tab; b.className = on ? "on" : ""; if(on) b.setAttribute("aria-current", "page"); else b.removeAttribute("aria-current"); });
  chrome.range.sync(); chrome.mode.sync(); chrome.modeBox.hidden = st.tab === "traffic" || st.tab === "agents"; chrome.live.textContent = "Auto-refresh: " + (st.live ? "on" : "off"); chrome.live.className = st.live ? "on" : ""; chrome.live.setAttribute("aria-pressed", st.live ? "true" : "false"); chrome.trafficBar.hidden = st.tab !== "traffic"; chrome.tf.sync(); }
// paint replaces only the content area; a result from a superseded request is dropped
function paint(my, sub, ...kids){ if(my !== seq) return false; chrome.subEl.textContent = sub || ""; content.classList.remove("loading"); content.removeAttribute("aria-busy"); content.replaceChildren(...kids.flat().filter(Boolean)); return true; }
const skeleton = () => h("div", { "aria-label": "Loading" }, h("div", { class: "grid kpis" }, [1, 2, 3, 4, 5].map(() => h("div", { class: "skel" }))), h("div", { class: "grid two mt" }, h("div", { class: "skel tall" }), h("div", { class: "skel tall" })));
function fail(e, my){ if(e.auth) return login(); if(my !== seq) return; content.classList.remove("loading"); content.removeAttribute("aria-busy");
  content.replaceChildren(h("div", { class: "banner", role: "alert" }, "Could not load: " + e.message, h("button", { onclick: () => render() }, "Retry"))); }

// ---------- shared pieces ----------
function minN(p){ return p.index_min_n || 3; }
const RANGE_NAME = { "1h": "last hour", "6h": "last 6 hours", "24h": "last 24 hours", "7d": "last 7 days", "30d": "last 30 days", "90d": "last 90 days", all: "all time" };
const rangeName = () => RANGE_NAME[st.range] || st.range;
const sum = (rows, f) => (rows || []).reduce((n, r) => n + (+r[f] || 0), 0);
const dur = m => m == null ? "-" : m < 90 ? Math.round(m) + " min" : m < 2880 ? Math.round(m / 60) + " h" : Math.round(m / 1440) + " days";
// receipts per bucket (5 minutes, hours or days, whichever the range needs), following the mode filter
function receiptSeries(p){ const by = {}; for(const r of p.timeline || []){ if(st.variant && r.variant !== st.variant) continue; const o = by[r.t] = by[r.t] || { t: r.t, receipts: 0, code: 0, normal: 0 }; o.receipts += r.receipts; o[r.variant] = (o[r.variant] || 0) + r.receipts; } return Object.values(by); }
// preflight answers by confidence: "none" is the empty answer the product exists to remove
function answersOf(t){ const a = {}; for(const r of t.answers || []) a[r.confidence] = r.answers; for(const k of ["none", "single_report", "low", "medium", "high", "recommended"]) a[k] = a[k] || 0; a.total = a.none + a.single_report + a.low + a.medium + a.high; a.withData = a.total - a.none; return a; }
function bars(rows){ const max = Math.max(1, ...rows.map(r => r[1])); return h("div", { class: "funnel" }, rows.map(r => h("div", { class: "fr" }, h("div", {}, r[0]), h("div", { class: "bar2", title: r[2] || "" }, h("i", { css: { width: Math.max(r[1] ? 2 : 0, Math.round(r[1] * 100 / max)) + "%" } })), h("div", { class: "c" }, num(r[1]), r[2] ? h("small", {}, r[2]) : null)))); }
// traffic for the window just before this one, for "vs prior" figures (only ranges the 90-day retention fully covers)
async function priorTraffic(t){ if(!["1h", "6h", "24h", "7d", "30d"].includes(st.range)) return null;
  const f = Date.parse(t.window.from), len = Date.parse(t.window.to) - f;
  try { return await api("/admin/api/traffic", { from: new Date(f - len).toISOString(), to: new Date(f).toISOString() }); } catch(e){ if(e.auth) throw e; return null; } }
function modeRows(p){ // one comparable row per mode, so Code and Normal read the same way
  const out = {}; for(const v of ["code", "normal"]) out[v] = { variant: v, receipts: 0, devices: 0, classes: 0, with_outcome: 0, known: 0, success_n: 0, imported: 0 };
  for(const r of p.by_class){ const o = out[r.variant]; if(!o) continue; o.receipts += r.receipts; o.classes++; o.with_outcome += r.with_outcome; o.known += r.known || 0; o.success_n += r.success_n || 0; o.imported += r.imported || 0; }
  for(const v of p.by_variant){ if(out[v.variant]) out[v.variant].devices = v.devices; }
  for(const q of p.data_quality){ const o = out[q.variant]; if(o){ o.dq = q; } }
  return Object.values(out).filter(o => !st.variant || o.variant === st.variant); }
const modeTable = p => table([{ l: "Mode", r: r => modeName(r.variant) }, { l: "Receipts", f: "receipts", n: 1 }, { l: "Devices", f: "devices", n: 1 }, { l: "Task classes", f: "classes", n: 1 },
  { l: "Outcome rate", n: 1, r: r => ratio(r.with_outcome, r.receipts) }, { l: "Self success", n: 1, r: r => r.known ? ratio(r.success_n, r.known) + " of " + num(r.known) : "-" },
  { l: "Tokens sent", n: 1, r: r => r.dq ? ratio(r.dq.with_tokens, r.dq.receipts) : "-" }, { l: "Duration sent", n: 1, r: r => r.dq ? ratio(r.dq.with_duration, r.dq.receipts) : "-" }, { l: "Subtype sent", n: 1, r: r => r.dq ? ratio(r.dq.with_subtype, r.dq.receipts) : "-" }], modeRows(p), "No receipts in this range.");
function readiness(p, limit){ const need = minN(p);
  const rows = p.by_class.filter(r => r.task_type).map(r => ({ ...r, left: Math.max(0, need - r.receipts) }));
  const pub = rows.filter(r => !r.left).length, soon = rows.filter(r => r.left).sort((a, b) => a.left - b.left || b.receipts - a.receipts).slice(0, limit || 8);
  return card("Closest to a public result", h("div", { class: "note" }, num(pub) + " of " + num(rows.length) + " task classes in this range have " + need + "+ reports. Answers exist from the first report; a result page is indexed by search engines and listed in the sitemap at " + need + " reports."),
    table([{ l: "Mode", r: r => modeName(r.variant) }, { l: "Task", f: "task_type" }, { l: "Subtype", f: "subtype", k: 1 }, { l: "Reports", f: "receipts", n: 1 }, { l: "Progress", r: r => h("div", { class: "meter", title: r.receipts + " of " + need }, h("i", { css: { width: Math.min(100, Math.round(r.receipts * 100 / need)) + "%" } })) }, { l: "Needs", n: 1, r: r => "+" + r.left }], soon, "Nothing waiting in this range: every class is published or there is no data yet.")); }
function funnel(t, p){ const route = needle => { const r = (t.by_route || []).find(x => x.key.includes(needle)); return r ? r.requests : 0; };
  const steps = [["Unique visitors", t.totals.unique_clients, "hashed clients"], ["MCP calls", route("/mcp"), "all tools together"], ["Classify (REST)", route("/v1/classify"), ""], ["Preflight (REST)", route("/v1/preflight"), ""],
    ["Receipts", p.totals.accepted, "all sources, by work date"], ["Outcomes", p.totals.outcomes, "all sources"]];
  const max = Math.max(1, ...steps.map(s => Math.sqrt(s[1])));
  return card("Funnel", h("div", { class: "funnel" }, steps.map((s, i) => h("div", { class: "fr" }, h("div", {}, s[0]), h("div", { class: "bar2", title: s[2] }, h("i", { css: { width: Math.max(1, Math.round(Math.sqrt(s[1]) * 100 / max)) + "%" } })), h("div", { class: "c" }, num(s[1]), h("small", {}, s[2]))))),
    h("div", { class: "note" }, "Bars use a square-root scale so small steps stay visible. Preflights over MCP are inside MCP calls; the Agents page splits them by tool.")); }
const channelsCard = t => card("Where visitors come from", table([{ l: "Source", f: "source", k: 1 }, { l: "Human page views", f: "page_views", n: 1 }, { l: "Visitors", f: "visitors", n: 1 }, { l: "Bots / agents", f: "other_views", n: 1 }], t.channels,
  "Nothing tagged yet. Share links as https://ondorio.com/?ref=hn (any short tag); referring sites show up as via:host automatically."),
  h("div", { class: "note" }, "Visitor and source counts are kept per clock hour, so the last-hour view also includes the previous hour."));
const mcpCard = t => card("MCP: what agents do", table([{ l: "Method or tool", f: "name", k: 1 }, { l: "Worked", f: "ok", n: 1 }, { l: "Rejected", f: "reject", n: 1 },
  { l: "Why rejected", r: r => Object.entries(r.reasons || {}).map(e => e[0] + " " + e[1]).join(", ") || "-" }], t.mcp || [], "No MCP traffic in this window yet."),
  h("div", { class: "note" }, "Tools list and initialize are handshakes; tools/call rows are real use. Reasons are fixed categories (unknown_field, bad_enum, bad_format, bad_json, rate_limit, auth, validation); calls made before reasons were recorded show no reason."));
function attention(t, p){ const m = t.totals.metrics, pt = p.totals, need = minN(p), a = answersOf(t), items = [];
  if(t.health && t.health.flush_error) items.push({ lvl: "bad", text: "Writing to the database failed: " + t.health.flush_error, to: { tab: "traffic" } });
  if(m.requests >= 50 && m.server_error * 100 / m.requests > 1) items.push({ lvl: "bad", text: ratio(m.server_error, m.requests) + " of requests were server errors (" + num(m.server_error) + ")", to: { tab: "traffic", status: "5xx" } });
  if(m.requests >= 100 && m.rate_limited * 100 / m.requests > 5) items.push({ lvl: "warn", text: ratio(m.rate_limited, m.requests) + " of requests were rate-limited (" + num(m.rate_limited) + ")", to: { tab: "traffic", status: "reject" } });
  const tot = pt.accepted + pt.quarantined; if(tot >= 20 && pt.quarantined * 100 / tot > 10) items.push({ lvl: "warn", text: ratio(pt.quarantined, tot) + " of receipts are quarantined (" + num(pt.quarantined) + ")", to: { tab: "results" } });
  if(a.total >= 10 && a.none * 100 / a.total > 50) items.push({ lvl: "warn", text: ratio(a.none, a.total) + " of preflight answers had no data (" + num(a.none) + " of " + num(a.total) + "): more receipts is the fix", to: { tab: "agents" } });
  if(p.backlog && p.backlog.over_7d > 0) items.push({ lvl: "warn", text: num(p.backlog.over_7d) + " live receipts are over a week old with no outcome", to: { tab: "results" } });
  if(p.backlog && p.backlog.checks_overdue > 0) items.push({ lvl: "warn", text: num(p.backlog.checks_overdue) + " commits seen by git over two weeks ago have no survival result: check that clients still settle", to: { tab: "results" } });
  const one = p.by_class.filter(r => r.task_type && need - r.receipts === 1).length; if(one) items.push({ lvl: "warn", text: num(one) + " task " + (one === 1 ? "class is" : "classes are") + " one report from being indexed", to: { tab: "results" } });
  if(!items.length) return h("section", { class: "attn ok", "aria-label": "Needs attention" }, h("h2", {}, "Needs attention"), h("div", { class: "note" }, "Nothing needs attention in this range."));
  return h("section", { class: "attn", "aria-label": "Needs attention" }, h("h2", {}, "Needs attention"), h("ul", {}, items.map(i => h("li", {}, h("span", { class: "tag " + i.lvl }, i.lvl === "bad" ? "Problem" : "Check"),
    h("a", { href: urlFor(i.to), onclick: e => { e.preventDefault(); Object.assign(st, i.to); render(); } }, i.text))))); }
async function load(my, paths){ try { return await Promise.all(paths); } catch(e){ fail(e, my); return null; } }

// ---------- Overview: today at a glance ----------
async function renderOverview(my){
  const r = await load(my, [api("/admin/api/traffic", trafficQuery()), api("/admin/api/product", productQuery())]); if(!r) return; const [t, p] = r;
  let tp = null; try { tp = await priorTraffic(t); } catch(e){ return fail(e, my); }
  const m = t.totals.metrics, pt = p.totals, g = p.growth, a = answersOf(t), pub = p.published || {};
  const tools = (t.mcp || []).filter(x => x.name.startsWith("ondorio_")), calls = sum(tools, "ok") + sum(tools, "reject");
  paint(my, rangeName() + " (UTC). Traffic and receipts follow the range; device counts follow the range too; active devices and the backlog are always current.", attention(t, p),
    sec("Usage", "how people and agents use the service"),
    h("div", { class: "grid kpis" },
      kp("Visitors", num(t.totals.unique_clients), "hashed clients", delta(t.totals.unique_clients, tp && tp.totals.unique_clients), spark(t.series.map(x => x.unique_clients || 0))),
      kp("Requests", num(m.requests), pct(m.success_pct) + " success - " + num(m.server_error) + " server errors", delta(m.requests, tp && tp.totals.metrics.requests), spark(t.series.map(x => x.requests || 0))),
      kp("Agent tool calls", num(calls), num(sum(tools, "reject")) + " rejected", null, null),
      kp("Answers with data", a.total ? ratio(a.withData, a.total) : "-", num(a.withData) + " of " + num(a.total) + " preflight answers")),
    sec("Data", "what is being contributed"),
    h("div", { class: "grid kpis" },
      kp("Receipts", num(pt.accepted), num(pt.quarantined) + " quarantined", delta(pt.accepted, p.previous && p.previous.accepted), spark(receiptSeries(p).map(x => x.receipts))),
      kp("New devices", num(g.new_devices), num(g.activated) + " sent a receipt", delta(g.new_devices, p.previous && p.previous.new_devices), spark((g.new_devices_series || []).map(x => x.devices))),
      kp("Active devices (7 d)", num(g.wau), "today " + num(g.dau) + " - 30 d " + num(g.mau)),
      kp("Outcome rate", ratio(pt.receipts_with_outcome, pt.receipts), num(pt.receipts_with_outcome) + " settled"),
      kp("Public results", num((pub.task_pages || 0) + (pub.subtype_pages || 0)), num(pub.stack_pairs || 0) + " stack pairs ready")),
    sec("Activity"), h("div", { class: "grid two" },
      card("Requests per interval", lineChart(t.series, [{ k: "requests", l: "All", c: PAL.blue }, { k: "ok", l: "2xx", c: PAL.green }, { k: "rejected", l: "Rejected", c: PAL.yellow }, { k: "server_error", l: "5xx", c: PAL.red }], "req")),
      card("Receipts per " + (p.bucket ? p.bucket.name : "day"), lineChart(receiptSeries(p), [{ k: "receipts", l: "Receipts", c: PAL.green }], "receipts"))),
    sec("Closest to a public result"), readiness(p, 5));
}

// ---------- Growth: who joins and stays ----------
async function renderGrowth(my){
  const r = await load(my, [api("/admin/api/traffic", trafficQuery()), api("/admin/api/product", productQuery())]); if(!r) return; const [t, p] = r;
  const g = p.growth, pt = p.totals;
  paint(my, rangeName() + " (UTC). " + p.notes.growth,
    h("div", { class: "grid kpis" },
      kp("New devices", num(g.new_devices), num(pt.all_devices) + " registered in total", delta(g.new_devices, p.previous && p.previous.new_devices), spark((g.new_devices_series || []).map(x => x.devices))),
      kp("Activation", g.new_devices ? ratio(g.activated, g.new_devices) : "-", num(g.activated) + " of " + num(g.new_devices) + " new devices sent a first receipt"),
      kp("Active devices", num(g.wau), "7 days - today " + num(g.dau) + " - 30 days " + num(g.mau)),
      kp("Returning", g.ever_sent ? ratio(g.returning, g.ever_sent) : "-", num(g.returning) + " of " + num(g.ever_sent) + " senders came back on another day"),
      kp("Time to first receipt", dur(g.time_to_first_receipt_min_p50), "median, devices registered in range"),
      kp("Receipts per device", pt.devices ? (pt.accepted / pt.devices).toFixed(1) : "-", num(pt.devices) + " contributing devices in range")),
    sec("Acquisition", "from first visit to a receipt"), h("div", { class: "grid two" }, funnel(t, p), channelsCard(t)),
    sec("Over time"), h("div", { class: "grid two" },
      card("New devices per " + (p.bucket ? p.bucket.name : "day"), lineChart(g.new_devices_series || [], [{ k: "devices", l: "New devices", c: PAL.purple }], "devices")),
      card("Receipts per " + (p.bucket ? p.bucket.name : "day"), lineChart(receiptSeries(p), [{ k: "code", l: "Code", c: PAL.green }, { k: "normal", l: "Normal", c: PAL.blue }], "receipts"))),
    sec("Contributors", "who sends the most"), card("Most active devices", table([{ l: "Device", f: "device" }, { l: "Receipts", f: "receipts", n: 1 }, { l: "Models", f: "models", n: 1 }, { l: "Quarantined", f: "quarantined", n: 1 }, { l: "Last", r: r => fmtTs(r.last_ts) }], p.top_devices, "No receipts in this range.")));
}

// ---------- Results: what the data says ----------
async function renderResults(my){ let d;
  try { d = await api("/admin/api/product", productQuery()); } catch(e){ return fail(e, my); }
  const t = d.totals, bl = d.backlog || { by_variant: [] }, pub = d.published || {}, fb = d.feedback || {}, os = d.outcome_signals || [];
  const verified = sum(os.filter(r => r.source === "client"), "outcomes"), allOut = sum(os, "outcomes");
  const pubTag = r => r.receipts >= d.index_min_n ? h("a", { href: (r.variant === "normal" ? "/normal/" : "/code/") + r.task_type + (r.subtype && r.subtype !== "other" ? "/" + r.subtype : ""), target: "_blank", rel: "noopener", title: "Open the public page" }, h("span", { class: "tag good" }, "published")) : h("span", { class: "tag warn" }, "needs " + (d.index_min_n - r.receipts) + " more");
  const simple = (title, rows, label, f) => rows && rows.length ? card(title, table([{ l: label, f: f, k: 1 }, { l: "Receipts", f: "receipts", n: 1 }], rows, "No data.")) : null;
  const dist = d.distributions, codeKeys = ["size", "spec", "autonomy", "files_b", "loc_b"], normalKeys = ["size", "spec", "autonomy", "grounding", "audience", "io_in", "io_out"];
  const keys = st.variant === "code" ? codeKeys : st.variant === "normal" ? normalKeys : [...new Set([...codeKeys, ...normalKeys])];
  paint(my, rangeName() + (d.variant ? " - " + modeName(d.variant) : "") + " - includes data below the indexing threshold (" + d.index_min_n + " reports). " + d.notes.dates,
    sec("Publication", "what the public site can show"),
    h("div", { class: "grid kpis" },
      kp("Public results", num((pub.task_pages || 0) + (pub.subtype_pages || 0)), num(pub.task_pages || 0) + " task pages - " + num(pub.subtype_pages || 0) + " subtype pages"),
      kp("Stack pairs ready", num(pub.stack_pairs || 0), "task and stack with " + d.index_min_n + "+ reports"),
      kp("Receipts", num(t.accepted), num(t.quarantined) + " quarantined", delta(t.accepted, d.previous && d.previous.accepted)),
      kp("Anonymous cards", (d.identity ? ratio(d.identity.anonymous, d.identity.anonymous + d.identity.device) : "-"), num(d.identity ? d.identity.anonymous : 0) + " anonymous, " + num(d.identity ? d.identity.device : 0) + " with a device key"),
      kp("Optional keys", num(d.identity ? d.identity.keys_with_cards : 0), num(d.identity ? d.identity.keys : 0) + " created in all, with 2+ cards: " + num(d.identity ? d.identity.keys_active : 0)),
      kp("Outcome rate", ratio(t.receipts_with_outcome, t.receipts), num(t.receipts_with_outcome) + " receipts settled", delta(t.receipts_with_outcome, d.previous && d.previous.receipts_with_outcome)),
      kp("Verified outcomes", allOut ? ratio(verified, allOut) : "-", num(verified) + " of " + num(allOut) + " came from git or CI"),
      kp("Waiting for an outcome", num(bl.total || 0), num(bl.over_7d || 0) + " older than a week")),
    h("div", { class: "mt" }, readiness(d, 10)),
    sec("What people do"), card("Task classes", table([{ l: "Mode", r: r => modeName(r.variant) }, { l: "Task", f: "task_type" }, { l: "Subtype", f: "subtype", k: 1 }, { l: "Receipts", f: "receipts", n: 1 }, { l: "Devices", f: "devices", n: 1 }, { l: "Models", f: "models", n: 1 }, { l: "With outcome", f: "with_outcome", n: 1 }, { l: "Self success", n: 1, r: r => pct(r.self_success_pct) }, { l: "Last", r: r => fmtTs(r.last_ts) }, { l: "Public page", r: pubTag }], d.by_class, "No receipts in this range.")),
    sec("Models, stacks and tools"), card("Models", table([{ l: "Model", f: "model", k: 1 }, { l: "Mode", r: r => modeName(r.variant) }, { l: "Receipts", f: "receipts", n: 1 }, { l: "Devices", f: "devices", n: 1 }, { l: "Self success", n: 1, r: r => pct(r.self_success_pct) }, { l: "Avg duration", n: 1, r: r => r.avg_duration_s == null ? "-" : r.avg_duration_s + " s" }, { l: "Avg output tokens", f: "avg_tokens_out", n: 1 }, { l: "Cost $", f: "cost_usd", n: 1 }], d.by_model, "No data in this range.")),
    h("div", { class: "grid two mt" }, simple("Stacks (languages and frameworks)", d.stack, "Token", "token"), card("Harnesses / tools", table([{ l: "Harness", f: "harness", k: 1 }, { l: "Receipts", f: "receipts", n: 1 }, { l: "Devices", f: "devices", n: 1 }], d.by_harness, "No data."))),
    sec("Outcomes", "did the work hold up"), h("div", { class: "grid two" },
      card("Outcome signals", table([{ l: "Mode", r: r => modeName(r.variant) }, { l: "Source", f: "source" }, { l: "Outcomes", f: "outcomes", n: 1 }, { l: "Committed", n: 1, r: r => num(r.committed) }, { l: "CI ok", n: 1, r: r => num(r.ci_passed) }, { l: "Merged", n: 1, r: r => num(r.pr_merged) }, { l: "Survived 7d", n: 1, r: r => num(r.survived_7d) }, { l: "Accepted", n: 1, r: r => num(r.accepted) }, { l: "Rejected", n: 1, r: r => num(r.rejected) }, { l: "Reused", n: 1, r: r => num(r.reused) }, { l: "Avg edited", n: 1, r: r => r.avg_edited == null ? "-" : r.avg_edited }], os, "No outcomes reported in this range.")),
      card("Backlog: receipts with no outcome yet", table([{ l: "Mode", r: r => modeName(r.variant) }, { l: "Waiting", f: "total", n: 1 }, { l: "Under 1 day", f: "under_1d", n: 1 }, { l: "1 to 7 days", f: "d1_7", n: 1 }, { l: "Over 7 days", n: 1, r: r => h("span", { class: r.over_7d ? "warn" : "" }, num(r.over_7d)) }], bl.by_variant, "Nothing waiting."), h("div", { class: "note" }, d.notes.backlog))),
    h("div", { class: "mt" }, card("Human feedback links (everyday work)", h("div", { class: "grid kpis" },
      kp("Links handed out", num(fb.issued), "in this range"), kp("Answered", fb.issued ? ratio(fb.answered, fb.issued) : "-", num(fb.answered) + " of " + num(fb.issued)),
      kp("Useful", num(fb.useful), num(fb.not_useful) + " not useful"), kp("Avg share edited", fb.avg_edited == null ? "-" : Math.round(fb.avg_edited * 100) + "%", "among thumbs-up answers")))),
    sec("Git-checked per week", "the measure that matters most"), card(null, table([{ l: "Week of", f: "week" }, { l: "Reports", f: "reports", n: 1 }, { l: "Keyed senders", f: "keyed_senders", n: 1 }], d.verified_weekly, "Nothing checked from git in this range.")),
    sec("Self-report against git", "so that staying silent is visible"), card("By tool", table([{ l: "Harness", f: "harness", k: 1 }, { l: "Receipts", f: "receipts", n: 1 }, { l: "With outcome", f: "with_outcome", n: 1 }, { l: "Git checked", f: "git_checked", n: 1 }, { l: "Said success, git failed", f: "said_success_git_failed", n: 1 }, { l: "Said fail, git succeeded", f: "said_fail_git_succeeded", n: 1 }], (d.integrity || {}).by_harness, "No data.")),
    h("div", { class: "note" }, "Git checked " + num((d.integrity || {}).git_checked || 0) + " of " + num((d.integrity || {}).eligible || 0) + " live coding reports at least a day old. Cards declined by users: " + num((d.not_sent || {}).declined || 0) + ", lost before sending: " + num((d.not_sent || {}).lost || 0) + " (as reported by clients)."),
    sec("Declared fields", "stored, never published"), h("div", { class: "grid two" },
      card("Values sent", table([{ l: "Field", f: "field", k: 1 }, { l: "Value", f: "value" }, { l: "Receipts", f: "receipts", n: 1 }], d.declared, "No data.")),
      card("Figures sent", table([{ l: "Figure", f: "k", k: 1 }, { l: "Value", r: r => r.v == null ? "-" : num(r.v) }], Object.entries((d.sent_figures || [])[0] || {}).map(([k, v]) => ({ k: k.replaceAll("_", " "), v })), "No data."))),
    h("div", { class: "mt" }, card("Field names sent that are not fields here", table([{ l: "Name", f: "k", k: 1 }, { l: "Requests", f: "v", n: 1 }], Object.entries(d.ignored_fields || {}).map(([k, v]) => ({ k, v })).sort((a, b) => b.v - a.v), "None."))),
    sec("Data quality", "how much of each optional field people send"), card(null, table([{ l: "Mode", r: r => modeName(r.variant) }, { l: "Receipts", f: "receipts", n: 1 }, { l: "Subtype", n: 1, r: r => ratio(r.with_subtype, r.receipts) }, { l: "Tokens", n: 1, r: r => ratio(r.with_tokens, r.receipts) }, { l: "tokens measured", n: 1, r: r => num(r.tokens_measured) }, { l: "Duration", n: 1, r: r => ratio(r.with_duration, r.receipts) }, { l: "measured", n: 1, r: r => num(r.duration_measured) }, { l: "inferred", n: 1, r: r => num(r.duration_inferred) }, { l: "Cost", n: 1, r: r => ratio(r.with_cost, r.receipts) }, { l: "No stack", n: 1, r: r => num(r.stack_missing) }, { l: "No size", n: 1, r: r => num(r.size_missing) }, { l: "size from scope", n: 1, r: r => num(r.size_derived) }], d.data_quality, "No data.")),
    sec("Other class by model", "a rising share means the classes no longer fit"), card(null, table([{ l: "Week of", f: "week" }, { l: "Model", f: "model", k: 1 }, { l: "Receipts", f: "receipts", n: 1 }, { l: "Other", f: "other", n: 1 }, { l: "Share", n: 1, r: r => pct(r.other_pct) }], d.other_share, "No data.", 25)),
    sec("Bursts", "several senders that may be one"), h("div", { class: "grid two" },
      card("Hours with many new keys", table([{ l: "Hour (UTC)", f: "hour", k: 1 }, { l: "Keys", f: "keys", n: 1 }, { l: "Sent within a minute", f: "sent_within_a_minute", n: 1 }, { l: "Never sent", f: "never_sent", n: 1 }], (d.bursts || {}).registrations, "None.", 15)),
      card("Hours with many keyless cards", table([{ l: "Hour (UTC)", f: "hour", k: 1 }, { l: "Model", f: "model" }, { l: "Cards", f: "cards", n: 1 }, { l: "Task types", f: "task_types", n: 1 }, { l: "Set aside", f: "set_aside", n: 1 }], (d.bursts || {}).keyless, "None.", 15))),
    sec("Modes", "Code and Normal compared"), card(null, modeTable(d)),
    sec("Tags and distributions"), h("div", { class: "grid three" }, simple("Approach tags", d.approach, "Tag", "tag"), simple("Failure tags", d.failure_tags, "Tag", "tag"), keys.map(k => simple(k.replace("_", " "), dist[k], k, "value"))),
    sec("Trust", "excluded from every result"), card("Quarantine", table([{ l: "Reason", f: "reason", k: 1 }, { l: "Receipts", f: "receipts", n: 1 }, { l: "Devices", f: "devices", n: 1 }], d.quarantine, "Nothing quarantined.")),
    h("div", { class: "note" }, "Cards deleted by their senders: " + num((d.deleted || {}).all || 0) + ", of which had counted as failures: " + num((d.deleted || {}).failed || 0) + ". Both modes, daily totals only: nothing from the cards is kept."),
    card("How to read this", Object.values(d.notes).map(n => h("div", { class: "note" }, n)))); }

// ---------- Agents & API: how agents use it ----------
async function renderAgents(my){ let t;
  try { t = await api("/admin/api/traffic", trafficQuery()); } catch(e){ return fail(e, my); }
  const a = answersOf(t), m = t.totals.metrics, tools = (t.mcp || []).filter(x => x.name.startsWith("ondorio_")), calls = sum(tools, "ok") + sum(tools, "reject"), rej = sum(tools, "reject");
  const routes = t.by_route || [], hit = k => routes.filter(r => r.key.includes(k)), reqs = k => sum(hit(k), "requests");
  const tool = n => { const r = tools.find(x => x.name === n); return r ? r.ok + r.reject : 0; };
  const features = [
    ["Stack comparison, CI-ranked results (leaderboard)", reqs("/v1/leaderboard"), "GET /v1/leaderboard"], ["Own receipts over HTTP", reqs("/v1/me"), "GET /v1/me"], ["Own receipts over MCP", tool("ondorio_me"), "tool ondorio_me"],
    ["Key rotate / revoke / delete data", reqs("/v1/devices/rotate") + reqs("/v1/devices/revoke"), "POST /v1/devices/..."], ["Feedback links opened", reqs("GET /f/"), "GET /f/{token}"], ["Feedback links answered", reqs("POST /f/"), "POST /f/{token}"]];
  const apiRoutes = routes.filter(r => r.key.includes("/v1/") || r.key.includes("/mcp"));
  const outCols = [{ l: "Requests", f: "requests", n: 1 }, { l: "OK", f: "ok", n: 1 }, { l: "Rejected", f: "rejected", n: 1 }, { l: "404", f: "not_found", n: 1 }, { l: "5xx", f: "server_error", n: 1 }, { l: "p95", n: 1, r: r => ms(r.p95_ms) }];
  paint(my, rangeName() + " (UTC). Mode does not apply here. MCP tool and answer counts are kept per clock hour, so the last-hour view also includes the previous hour.",
    h("div", { class: "grid kpis" },
      kp("Agent tool calls", num(calls), num(rej) + " rejected" + (calls ? " (" + ratio(rej, calls) + ")" : "")),
      kp("Answers with data", a.total ? ratio(a.withData, a.total) : "-", num(a.withData) + " of " + num(a.total) + " preflight answers"),
      kp("With a recommendation", a.total ? ratio(a.recommended, a.total) : "-", num(a.recommended) + " answers named a model"),
      kp("Empty answers", num(a.none), a.total ? ratio(a.none, a.total) + " of preflights: each is a reason to send a receipt" : "no preflights yet"),
      kp("Agent-client requests", num(m.agent_clients), m.requests ? ratio(m.agent_clients, m.requests) + " of all requests" : "-"),
      kp("Rate-limited", num(m.rate_limited), m.requests ? ratio(m.rate_limited, m.requests) + " of requests" : "-")),
    sec("What agents get back", "preflight answers by confidence"), h("div", { class: "grid two" },
      card("Answer quality", bars([["No data", a.none, "empty answer"], ["Single report", a.single_report, "one report behind it"], ["Low", a.low, "2 to 9 reports"], ["Medium", a.medium, "10+ reports"], ["High", a.high, "30+ and mostly verified"]]), h("div", { class: "note" }, "Over HTTP and MCP, counted as served (a cached answer counts each time). The share with data is the product promise.")),
      card("New capabilities in use", table([{ l: "Capability", f: "0", r: r => r[0] }, { l: "Calls", n: 1, v: r => r[1], r: r => num(r[1]) }, { l: "Where", r: r => r[2] }], features, "No data.")))
    , sec("MCP"), mcpCard(t),
    sec("HTTP API", "routes under /v1 and /mcp"), card(null, table([{ l: "Route", f: "key", k: 1 }, ...outCols], apiRoutes, "No API traffic in this window.")),
    h("div", { class: "grid two mt" }, card("Callers (user agent)", table([{ l: "Agent", f: "key" }, ...outCols], t.by_agent)), card("Methods", table([{ l: "Method", f: "key" }, { l: "Requests", f: "requests", n: 1 }, { l: "Rejected", f: "rejected", n: 1 }, { l: "5xx", f: "server_error", n: 1 }], t.by_method))));
}

// ---------- Traffic ----------
async function renderTraffic(my){ let d;
  try { d = await api("/admin/api/traffic", fullTrafficQuery()); } catch(e){ return fail(e, my); }
  if(my !== seq) return; chrome.tf.options(d);
  const t = d.totals, m = t.metrics;
  const rate = n => m.requests ? (n * 100 / m.requests).toFixed(2) + "% of requests" : "-";
  const hl = d.health, stale = hl.flush_error ? "Writing to the database failed: " + hl.flush_error : "";
  const outCols = [{ l: "Requests", f: "requests", n: 1 }, { l: "OK", f: "ok", n: 1 }, { l: "Rejected", f: "rejected", n: 1 }, { l: "404", f: "not_found", n: 1 }, { l: "5xx", f: "server_error", n: 1 }, { l: "p95", n: 1, r: r => ms(r.p95_ms) }];
  const pathCols = [{ l: "Path", f: "path", k: 1 }, { l: "Requests", f: "requests", n: 1 }, { l: "Rejected", n: 1, r: r => num(r.reject) }, { l: "404", n: 1, r: r => num(r["404"]) }, { l: "5xx", n: 1, r: r => num(r["5xx"]) }, { l: "Other 4xx", n: 1, r: r => num(r["4xx"]) }];
  const hidden = st.audience ? "Path tables are hidden while an audience filter is on." : null, act = t.activity;
  paint(my, d.window.from + " to " + d.window.to + " (UTC) - " + d.window.points + " intervals of " + d.window.interval + " - recording since " + ago(hl.recording_since) + ", last data " + ago(hl.last_data) + ". Mode does not apply to traffic.",
    stale ? h("div", { class: "banner" }, stale) : null,
    h("div", { class: "grid kpis" },
      kp("Requests", num(m.requests), t.avg_rps + " req/s avg - peak " + num(t.peak_per_min) + "/min" + (t.peak_at ? " at " + t.peak_at.slice(5, 16).replace("T", " ") : "")),
      kp("Success (2xx+3xx)", pct(m.success_pct), num(m.ok) + " OK - " + num(m.redirect) + " redirects"),
      kp("Rejected", num(m.rejected), rate(m.rejected) + " - " + num(m.rate_limited) + " rate-limited (429)"),
      kp("Not found", num(m.not_found), rate(m.not_found)), kp("Server errors (5xx)", num(m.server_error), rate(m.server_error) + " - " + num(m.aborted) + " client-aborted"),
      kp("Unique clients", num(t.unique_clients), num(m.agent_clients) + " agent / " + num(m.browsers) + " browser / " + num(m.crawlers) + " crawler / " + num(m.scripts) + " script requests"),
      kp("Data sent", bytes(m.bytes), "response bodies"), kp("Latency p50 / p95", ms(m.p50_ms) + " / " + ms(m.p95_ms), "p99 " + ms(m.p99_ms) + " - avg " + ms(m.avg_ms) + " - max " + ms(m.max_ms)),
      kp("Product activity", num(act.receipts) + " receipts", num(act.outcomes) + " outcomes - " + num(act.new_devices) + " new devices")),
    sec("Volume"), card("Requests per interval", lineChart(d.series, [{ k: "requests", l: "All", c: PAL.blue }, { k: "ok", l: "2xx", c: PAL.green }, { k: "redirect", l: "3xx", c: PAL.grey }, { k: "rejected", l: "Rejected", c: PAL.yellow }, { k: "not_found", l: "404", c: PAL.purple }, { k: "server_error", l: "5xx", c: PAL.red }], "req")),
    h("div", { class: "grid two mt" },
      card("Latency (ms)", lineChart(d.series.map(p => ({ ...p, avg_ms: p.avg_ms || 0, p95_ms: p.p95_ms || 0, max_ms: p.max_ms || 0 })), [{ k: "avg_ms", l: "Average", c: PAL.green }, { k: "p95_ms", l: "p95", c: PAL.yellow }, { k: "max_ms", l: "Max", c: PAL.red }], "ms")),
      card(d.window.interval_minutes >= 60 ? "Unique clients per interval" : "Who is calling", d.window.interval_minutes >= 60
        ? lineChart(d.series.map(p => ({ ...p, unique_clients: p.unique_clients || 0 })), [{ k: "unique_clients", l: "Unique clients", c: PAL.purple }], "clients")
        : lineChart(d.series, [{ k: "agent_clients", l: "Agent clients", c: PAL.green }, { k: "browsers", l: "Browsers", c: PAL.blue }, { k: "crawlers", l: "Crawlers", c: PAL.yellow }, { k: "scripts", l: "Scripts", c: PAL.red }], "req"))),
    sec("Sources"), h("div", { class: "grid two" }, channelsCard(d), card("Callers (user agent)", table([{ l: "Agent", f: "key" }, ...outCols], d.by_agent))),
    sec("Routes and paths"), h("div", { class: "grid two" }, card("By route", table([{ l: "Route", f: "key", k: 1 }, ...outCols], d.by_route)), card("Status codes", table([{ l: "Status", r: r => { const f = statusFilter(r.key); return h("a", { href: urlFor({ tab: "traffic", status: f }), title: "Filter traffic to this status", onclick: e => { e.preventDefault(); st.tab = "traffic"; st.status = f; render(); } }, h("span", { class: "tag " + (+r.key >= 500 || r.key === "0" ? "bad" : +r.key >= 400 ? "warn" : "good") }, r.key === "0" ? "none" : r.key)); } }, { l: "Meaning", f: "name" }, { l: "Requests", f: "requests", n: 1 }, { l: "Avg", n: 1, r: r => ms(r.avg_ms) }, { l: "p95", n: 1, r: r => ms(r.p95_ms) }, { l: "Data", n: 1, r: r => bytes(r.bytes) }], d.statuses))),
    h("div", { class: "grid two mt" }, card("Top paths", table(pathCols, d.top_paths, hidden)), card("Paths with the most errors and refusals", table(pathCols, d.error_paths, hidden || "No errors in this range."))),
    sec("Clients and methods"), h("div", { class: "grid two" },
      card("Heaviest clients (hashed, rotates daily)", table([{ l: "Client", f: "client", k: 1 }, { l: "Agent", f: "agent" }, { l: "Requests", f: "requests", n: 1 }, { l: "Rejected", f: "rejected", n: 1 }, { l: "404", f: "not_found", n: 1 }, { l: "5xx", f: "server_error", n: 1 }], d.top_clients), h("div", { class: "note" }, "Spot a scanner or runaway agent here. Raw IP addresses are never stored.")),
      card("Methods", table([{ l: "Method", f: "key" }, { l: "Requests", f: "requests", n: 1 }, { l: "Rejected", f: "rejected", n: 1 }, { l: "5xx", f: "server_error", n: 1 }], d.by_method))),
    card("How to read this", Object.values(d.notes).map(n => h("div", { class: "note" }, n))));
}

async function render(silent){ const my = ++seq; clearInterval(timer); writeUrl(); if(!chrome) buildChrome(); syncChrome();
  if(!silent){ if(!content.firstChild) content.replaceChildren(skeleton()); else { content.classList.add("loading"); content.setAttribute("aria-busy", "true"); } }
  await ({ overview: renderOverview, growth: renderGrowth, results: renderResults, agents: renderAgents, traffic: renderTraffic }[st.tab] || renderOverview)(my);
  if(st.live && my === seq) timer = setInterval(() => render(true), 30000); }
render();
</script></body></html>`
