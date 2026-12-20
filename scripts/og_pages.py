#!/usr/bin/env python3
"""Render per-page social cards (1200x630) into site/og-*.png with headless Chrome. Same look as scripts/og.svg.
Usage: python3 scripts/og_pages.py   (needs Google Chrome; re-run only when the card text changes)"""
import os, subprocess, tempfile, html

CHROME = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
CARDS = {
    "og-code-mode": ("Code mode", "Did the model's change survive?", "Outcomes checked from git and CI, days later."),
    "og-normal-mode": ("Normal mode", "Which answer did people keep?", "Accepted, edited or reused: real outcomes, no install."),
    "og-start": ("Get started", "Pick how you work, 30 seconds.", "Browser, one command, connector or API. No account."),
    "og-connect": ("Connect", "One URL for your AI assistant.", "Claude, ChatGPT, Cursor, VS Code, Codex and more."),
    "og-agents": ("For AI agents", "HTTP, MCP and llms.txt.", "Strict JSON, an OpenAPI spec, read for free."),
    "og-trust": ("Trust and safety", "How Ondorio resists poisoning.", "Quarantine, reputation, caps and signed answers."),
}
T = lambda s: html.escape(s)
for name, (tag, head, sub) in CARDS.items():
    svg = f'''<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="630" viewBox="0 0 1200 630"><rect width="1200" height="630" fill="#0b0d10"/>
<rect x="60" y="60" width="1080" height="510" rx="28" fill="#12161b" stroke="#222a33" stroke-width="2"/>
<text x="110" y="170" font-family="Helvetica,Arial,sans-serif" font-size="64" font-weight="700" fill="#e8edf2">ondo<tspan fill="#45e0a0">rio</tspan></text>
<text x="110" y="250" font-family="Helvetica,Arial,sans-serif" font-size="30" fill="#45e0a0">{T(tag)}</text>
<text x="110" y="350" font-family="Helvetica,Arial,sans-serif" font-size="60" font-weight="700" fill="#e8edf2">{T(head)}</text>
<text x="110" y="420" font-family="Helvetica,Arial,sans-serif" font-size="32" fill="#93a0ad">{T(sub)}</text>
<text x="110" y="520" font-family="Helvetica,Arial,sans-serif" font-size="30" fill="#93a0ad">ondorio.com</text></svg>'''
    with tempfile.TemporaryDirectory() as d:
        f = os.path.join(d, "c.html")
        open(f, "w").write('<body style="margin:0;background:#0b0d10">' + svg)
        out = os.path.join(os.path.dirname(__file__), "..", "site", name + ".png")
        subprocess.run([CHROME, "--headless=new", "--disable-gpu", "--hide-scrollbars", "--window-size=1200,630",
                        "--screenshot=" + out, "file://" + f], check=True, capture_output=True)
    print(name, os.path.getsize(out))
