// Progressive enhancement only: every page works without this file. Adds copy buttons to command and code blocks.
(function () {
  "use strict";
  if (!navigator.clipboard) return;
  document.querySelectorAll("pre, .cmd").forEach(function (el) {
    var text = (el.querySelector("code") || el).textContent.replace(/^\s*\$\s*/, "").trim();
    if (!text) return;
    var b = document.createElement("button");
    b.type = "button";
    b.className = "copy";
    b.textContent = "Copy";
    b.setAttribute("aria-label", "Copy to clipboard");
    b.addEventListener("click", function () {
      navigator.clipboard.writeText(text).then(function () {
        b.textContent = "Copied";
        setTimeout(function () { b.textContent = "Copy"; }, 1500);
      }, function () { b.textContent = "Press Ctrl+C"; });
    });
    if (el.tagName === "PRE") { el.style.position = "relative"; }
    el.appendChild(b);
  });
})();

// Home page: replace the fallback line with three live-count tiles (textContent only). Without JavaScript the line stays.
(function () {
  "use strict";
  var el = document.getElementById("proof");
  if (!el || !window.fetch) return;
  fetch("/v1/stats", { headers: { Accept: "application/json" } }).then(function (r) { return r.ok ? r.json() : null; }).then(function (d) {
    var s = d && d.stats;
    if (!s || !(s.receipts > 0)) return;
    var n = function (v) { return Number(v).toLocaleString("en-US"); };
    var tile = function (label, value) {
      var a = document.createElement("a"); a.href = "/state"; a.className = "tile";
      var l = document.createElement("span"); l.className = "tl"; l.textContent = label;
      var v = document.createElement("span"); v.className = "tv"; v.textContent = n(value);
      a.appendChild(l); a.appendChild(v); return a;
    };
    var ul = document.createElement("div"); ul.className = "tiles"; ul.setAttribute("role", "group"); ul.setAttribute("aria-label", "Live counts");
    ul.appendChild(tile("Receipts", s.receipts)); ul.appendChild(tile("Contributors", s.devices)); ul.appendChild(tile("Checked from git", s.receipts_with_verified_outcome || 0));
    el.replaceChildren(ul);
  }).catch(function () {});
})();

// Header menus are <details> elements (they work without JavaScript); this closes an open one on outside click or Escape.
(function () {
  "use strict";
  function closeAll(except) { document.querySelectorAll("header details[open]").forEach(function (d) { if (d !== except) d.removeAttribute("open"); }); }
  document.addEventListener("click", function (e) { closeAll(e.target.closest ? e.target.closest("header details") : null); });
  document.addEventListener("keydown", function (e) { if (e.key === "Escape") closeAll(null); });
})();

/* Glossary tooltips: the first mention of each term on a page gets a dotted underline and a plain-language definition.
   Text is only ever wrapped with createElement/textContent; code, links, headings and the glossary itself are skipped. */
(function () {
  "use strict";
  var G = window.ONDORIO_GLOSSARY, main = document.getElementById("main");
  if (!G || !main || document.getElementById("glossary") || !document.createTreeWalker) return;
  var terms = Object.keys(G), seen = {}, skip = /^(A|CODE|PRE|H1|H2|H3|H4|BUTTON|SCRIPT|STYLE|SUMMARY|ABBR|SELECT|TEXTAREA|INPUT|LABEL)$/;
  var re = new RegExp("\\b(" + terms.map(function (t) { return t.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"); }).join("|") + ")(s|es)?\\b", "i");
  var w = document.createTreeWalker(main, NodeFilter.SHOW_TEXT, { acceptNode: function (n) {
    for (var p = n.parentNode; p && p !== main; p = p.parentNode) if (skip.test(p.nodeName) || (p.getAttribute && p.getAttribute("aria-hidden") === "true")) return NodeFilter.FILTER_REJECT;
    return re.test(n.nodeValue) ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_REJECT; } });
  var nodes = [], n; while ((n = w.nextNode())) nodes.push(n);
  nodes.forEach(function (t) {
    var m = re.exec(t.nodeValue); if (!m) return;
    var key = m[1].toLowerCase(); if (seen[key] || !G[key]) return; seen[key] = 1;
    var a = document.createElement("abbr"); a.className = "term"; a.title = G[key]; a.tabIndex = 0; a.textContent = m[0];
    var rest = t.splitText(m.index); rest.nodeValue = rest.nodeValue.slice(m[0].length); t.parentNode.insertBefore(a, rest);
  });
})();
