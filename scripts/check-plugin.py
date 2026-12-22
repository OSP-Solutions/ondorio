#!/usr/bin/env python3
"""Local stand-in for the Anthropic directory's plugin validation: applies the published pre-submission checklist (claude.com/docs/plugins)
to plugins/ondorio. It does not replace `claude plugin validate` or the portal's Validate; it catches the automated items we can check offline.
Usage: python3 scripts/check-plugin.py [plugin-dir]"""
import json, os, re, sys
root = sys.argv[1] if len(sys.argv) > 1 else "plugins/ondorio"
res = []  # (level, message)
def add(level, msg): res.append((level, msg))

mp = os.path.join(root, ".claude-plugin", "plugin.json")
if not os.path.isfile(mp): add("BLOCKS", "No plugin.json"); m = {}
else: m = json.load(open(mp))
name = m.get("name", "")
if not re.fullmatch(r"[a-z0-9]([a-z0-9-]{0,62}[a-z0-9])?", name): add("WARN", f"name {name!r} should be lowercase letters, digits, hyphens, max 64")
if name in {"claude", "anthropic", "official", "plugin", "mcp", "test"}: add("HELD", "name is a reserved word")
for k in ("description", "author", "version"):
    if not m.get(k): add("WARN", f"plugin.json missing {k}")
if not (m.get("license") or any(os.path.isfile(os.path.join(root, f)) for f in ("LICENSE", "LICENSE.md", "LICENSE.txt"))): add("BLOCKS", "License missing")
readme = next((os.path.join(root, f) for f in ("README.md", "README") if os.path.isfile(os.path.join(root, f))), None)
if not readme: add("BLOCKS", "README missing")
else:
    t = re.sub(r"```.*?```", "", open(readme).read(), flags=re.S); t = re.sub(r"(?m)^( {4}|\t).*$", "", t)
    if len(re.findall(r"\w+", t)) < 40: add("BLOCKS", "README too short (under 40 words outside code blocks)")

files = []
for d, dn, fn in os.walk(root):
    for f in fn: files.append(os.path.join(d, f))
    for x in dn + fn:
        if x in {".DS_Store", "Thumbs.db", "desktop.ini", "__MACOSX"}: add("BLOCKS", f"junk file {x}")
        if re.search(r'[:<>"|?*]|[. ]$', x) or x.split(".")[0].lower() in {"con", "prn", "aux", "nul"}: add("STOPS", f"invalid file name {x!r}")
        if os.path.islink(os.path.join(d, x)): add("BLOCKS", f"symlink {x}")
if len(files) > 512: add("HELD", "more than 512 files")
TEXT = {".md", ".json", ".txt", ".svg", ".yml", ".yaml", ".toml", ".sh", ".js", ".py", ""}; IMG = {".png", ".jpg", ".jpeg", ".gif", ".webp"}
for f in files:
    ext = os.path.splitext(f)[1].lower(); size = os.path.getsize(f)
    if size > 5 << 20: add("STOPS", f"{f} over 5 MiB")
    if ext in IMG: continue
    if ext not in TEXT: add("HELD", f"non-text file {f}")
    elif size > 256 << 10: add("HELD", f"{f} over 256 KiB")
    else:
        try: open(f, encoding="utf-8").read()
        except Exception: add("HELD", f"{f} is not plain text")

def load(p):
    try: return json.load(open(os.path.join(root, p)))
    except FileNotFoundError: return None
    except Exception as e: add("BLOCKS", f"{p} is not valid JSON: {e}"); return None
mcp = load(".mcp.json")
if mcp:
    for n, s in (mcp.get("mcpServers") or {}).items():
        if "url" in s:
            if s.get("type") not in {"http", "sse", "ws"}: add("BLOCKS", f"mcp server {n}: type must be http, sse or ws")
            if not re.match(r"^(https|wss)://", s["url"]) and not s["url"].startswith("${user_config."): add("BLOCKS", f"mcp server {n}: url must be absolute https/wss")
            for h in (s.get("headers") or {}).values():
                if re.search(r"(?i)(bearer\s+[A-Za-z0-9._-]{16,}|sk-[A-Za-z0-9]{10,}|ghp_[A-Za-z0-9]{10,})", str(h)): add("BLOCKS", "secret in MCP headers")
hk = load("hooks/hooks.json")
if hk is not None and any(h.get("type") for g in sum((hk.get("hooks") or {}).values(), []) for h in g.get("hooks", [])):
    add("BLOCKS", "hooks of any type are accepted only from Verified organizations: remove them (a skill or slash command can hold instructions instead)")
ic = [f for f in (".claude-plugin/icon.png", ".claude-plugin/icon.jpg") if os.path.isfile(os.path.join(root, f))]
if not ic: add("WARN", "no square icon: add .claude-plugin/icon.png (512-2048 px, under 2 MB)")
else:
    import struct
    b = open(os.path.join(root, ic[0]), "rb").read(); w, h2 = struct.unpack(">II", b[16:24]) if b[:4] == b"\x89PNG" else (0, 0)
    if ic[0].endswith(".png") and (w != h2 or not 512 <= w <= 2048 or len(b) > 2 << 20): add("WARN", f"icon must be square 512-2048 px under 2 MB (is {w}x{h2}, {len(b)} bytes)")
if m.get("privacyPolicyUrl") is None: add("WARN", "set privacyPolicyUrl in plugin.json")
if m.get("termsOfServiceUrl") is None: add("WARN", "set termsOfServiceUrl in plugin.json")
if hk:
    if not isinstance(hk.get("hooks"), (dict,)) and "modules" not in hk: add("BLOCKS", "hooks.json needs a top-level hooks object or modules array")
    EVENTS = {"PreToolUse", "PostToolUse", "Notification", "UserPromptSubmit", "Stop", "SubagentStop", "PreCompact", "SessionStart", "SessionEnd"}
    for ev, groups in (hk.get("hooks") or {}).items():
        if ev not in EVENTS: add("BLOCKS", f"unknown hook event {ev}")
        for g in groups:
            for h in g.get("hooks", []):
                c = h.get("command", "")
                if h.get("type") == "command":
                    m2 = re.search(r"\bnpx\s+(?:-y\s+)?(\S+)", c)
                    if m2 and not re.search(r"@\d+\.\d+\.\d+$", m2.group(1)): add("BLOCKS", f"npx package not pinned to an exact version: {m2.group(1)}")
                    elif m2: add("HELD", f"pinned npx package {m2.group(1)} in a hook (always held for a reviewer)")
                    if re.search(r"\.\./|\$\(|`", c): add("BLOCKS", "hook command uses path climbing or substitution")
                if h.get("type") == "http" and not str(h.get("url", "")).startswith("https://"): add("BLOCKS", "http hook needs an https url")
if m.get("hooks") and "hooks/hooks.json" in str(m.get("hooks")): add("WARN", "hooks/hooks.json should not be listed in plugin.json")
for f in files:
    if f.endswith("SKILL.md"):
        t = open(f).read(); fm = re.match(r"^---\n(.*?)\n---\n", t, re.S)
        if not fm: add("BLOCKS", f"{f}: missing YAML front matter"); continue
        d = re.search(r"(?m)^description:\s*(.+)$", fm.group(1))
        if not d: add("WARN", f"{f}: no description")
for f in files:
    t = open(f, encoding="utf-8", errors="ignore").read() if os.path.splitext(f)[1].lower() in TEXT else ""
    if re.search(r"(sk-[A-Za-z0-9]{20,}|ghp_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16}|-----BEGIN [A-Z ]*PRIVATE KEY)", t): add("BLOCKS", f"possible credential in {f}")
if not res: print("no findings")
for lvl, msg in res: print(f"{lvl:7} {msg}")
sys.exit(1 if any(l in ("BLOCKS", "STOPS") for l, _ in res) else 0)
