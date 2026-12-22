#!/usr/bin/env python3
"""Offline policy gate for the Claude plugin and the MCP listing. Run before every push and in CI.
It encodes the rules in docs/policy-checklist.md. It does not replace `claude plugin validate` or the directory portal's Validate:
those run when the CLI is installed / when you press the button, and this script says so when it skips them.
Usage: python3 scripts/policy-check.py   (exit 1 on any failure)"""
import json, os, re, shutil, subprocess, sys

P = "plugins/ondorio"
fails, notes = [], []
def fail(m): fails.append(m)
def read(p):
    try: return open(p, encoding="utf-8").read()
    except OSError: fail(f"missing file {p}"); return ""
def files(root):
    out = []
    for d, _, fn in os.walk(root):
        out += [os.path.join(d, f) for f in fn]
    return sorted(out)

# --- plugin: only the expected files, nothing that runs or installs ---
want = {".claude-plugin/icon.png", ".claude-plugin/plugin.json", ".mcp.json", "README.md", "commands/lookup.md", "commands/publish.md", "skills/ondorio/SKILL.md"}
extra_ok = {"commands/key.md"}  # optional read-only explainer, allowed if present
have = {os.path.relpath(f, P) for f in files(P)}
if not want <= have: fail(f"plugin is missing files: {sorted(want - have)}")
if have - want - extra_ok: fail(f"plugin has unexpected files: {sorted(have - want - extra_ok)}")
for bad in ("hooks", "hooks.json", "scripts"):
    if os.path.exists(os.path.join(P, bad)): fail(f"plugin must not contain {bad}")

text_files = [f for f in files(P) if f.endswith((".md", ".json"))] + [".claude-plugin/marketplace.json"]
blob = {f: read(f) for f in text_files}
rules = [
    (r"after (every|each) task|call `?ondorio_receipt`? once|receipt_template|always (call|record)|pre-?filled", "automatic-recording or template wording"),
    (r"npx|npm (i|install)|init --hooks|pip install|curl [^|\n]*\| *(sh|bash)", "install, hook or script pointer"),
    (r"(store|save|remember|persist) (the |your )?(device[_ ])?key", "tells Claude to store a key"),
]
for f, t in blob.items():
    rel = os.path.relpath(f, P) if f.startswith(P) else f
    for rx, what in rules:
        # README/SKILL may say "Claude never saves the key"; the rule bans instructions, so only flag non-negated lines
        for line in t.splitlines():
            if re.search(rx, line, re.I) and not re.search(r"\b(never|not|no|nothing|without|don't|do not)\b", line, re.I):
                fail(f"{rel}: {what}: {line.strip()[:100]}")
skill, readme = read(f"{P}/skills/ondorio/SKILL.md"), read(f"{P}/README.md")
if "Consent first" not in skill: fail("SKILL.md must keep the 'Consent first' rule")
if "Nothing is sent automatically" not in readme: fail("README must say 'Nothing is sent automatically'")

# --- manifests agree ---
def j(p):
    try: return json.loads(read(p))
    except json.JSONDecodeError as e: fail(f"{p}: invalid JSON ({e})"); return {}
pj, mk, mcp = j(f"{P}/.claude-plugin/plugin.json"), j(".claude-plugin/marketplace.json"), j(f"{P}/.mcp.json")
pkg, reg = j("client/package.json"), j("registry/server.json")
if mk.get("plugins", [{}])[0].get("description") != pj.get("description"): fail("marketplace.json description differs from plugin.json")
v = pj.get("version")
if not (v and v == pkg.get("version") == reg.get("version")): fail(f"versions disagree: plugin {v}, client {pkg.get('version')}, registry {reg.get('version')}")
urls = [s.get("url") for s in mcp.get("mcpServers", {}).values()]
if urls != ["https://ondorio.com/mcp"]: fail(f"plugin .mcp.json must point only at https://ondorio.com/mcp, got {urls}")
if set(mcp.get("mcpServers", {}).get("ondorio", {})) - {"type", "url"}: fail(".mcp.json must not carry headers or env")

# --- contact address and no personal address anywhere tracked ---
tracked = subprocess.run(["git", "ls-files"], capture_output=True, text=True).stdout.split()
for f in tracked:
    if f.endswith((".png", ".jpg", ".zip", ".svg")) or f.startswith("docs/plan-"): continue
    try: t = open(f, encoding="utf-8").read()
    except (OSError, UnicodeDecodeError): continue
    if "gmail.com" in t: fail(f"{f}: personal address (gmail.com) found; use hello@ondorio.com")

# --- MCP surface is checked by the Go tests and the golden tools/list file ---
if not os.path.exists("testdata/tools-list.golden.json"): fail("testdata/tools-list.golden.json missing (run UPDATE_GOLDEN=1 go test -run ToolsList)")

# --- external validators: report skipped, never pass silently ---
if shutil.which("claude"):
    r = subprocess.run(["claude", "plugin", "validate", P], capture_output=True, text=True)
    if r.returncode: fail("claude plugin validate: " + (r.stdout + r.stderr).strip()[:300])
else: notes.append("SKIPPED: `claude plugin validate` (claude CLI not installed)")
notes.append("NOT RUN: the directory portal's Validate button (press it yourself before submitting)")

for n in notes: print(n)
for m in fails: print("FAIL:", m)
print("policy check:", "FAILED" if fails else "ok")
sys.exit(1 if fails else 0)
