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
