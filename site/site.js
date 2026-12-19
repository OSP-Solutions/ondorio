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
