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

// Home page: replace the proof line's fallback text with live counts. Same single line, so nothing shifts.
(function () {
  "use strict";
  var el = document.getElementById("proof");
  if (!el || !window.fetch) return;
  fetch("/v1/stats", { headers: { Accept: "application/json" } }).then(function (r) { return r.ok ? r.json() : null; }).then(function (d) {
    var s = d && d.stats;
    if (!s || !(s.receipts > 0)) return;
    var n = function (v) { return Number(v).toLocaleString("en-US"); };
    var v = s.receipts_with_verified_outcome;
    el.innerHTML = "<b>" + n(s.receipts) + "</b> " + (s.receipts === 1 ? "receipt" : "receipts") + " from <b>" + n(s.devices) + "</b> " +
      (s.devices === 1 ? "device" : "devices") + (v > 0 ? ", <b>" + n(v) + "</b> with an outcome checked from git" : "") +
      ". <a href=\"/state\">State of the data</a>";
  }).catch(function () {});
})();

// Header menus are <details> elements (they work without JavaScript); this closes an open one on outside click or Escape.
(function () {
  "use strict";
  function closeAll(except) { document.querySelectorAll("header details[open]").forEach(function (d) { if (d !== except) d.removeAttribute("open"); }); }
  document.addEventListener("click", function (e) { closeAll(e.target.closest ? e.target.closest("header details") : null); });
  document.addEventListener("keydown", function (e) { if (e.key === "Escape") closeAll(null); });
})();
