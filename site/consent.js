/* Ondorio analytics consent. Google Analytics loads ONLY after the visitor clicks Accept.
   Decline (or no answer) means no Google script is ever requested. Choice is kept in localStorage. */
(function () {
  var s = document.currentScript, id = s && s.getAttribute("data-ga"), K = "ondorio-consent";
  if (!id) return;
  function get() { try { return localStorage.getItem(K); } catch (e) { return null; } }
  function set(v) { try { localStorage.setItem(K, v); } catch (e) {} }
  function load() {
    if (window.__ondorioGA) return; window.__ondorioGA = 1;
    window.dataLayer = window.dataLayer || [];
    window.gtag = function () { window.dataLayer.push(arguments); };
    window.gtag("js", new Date());
    window.gtag("config", id, { anonymize_ip: true });
    var t = document.createElement("script"); t.async = true;
    t.src = "https://www.googletagmanager.com/gtag/js?id=" + encodeURIComponent(id);
    document.head.appendChild(t);
  }
  function banner() {
    var back = document.activeElement, d = document.createElement("div");
    d.className = "consent"; d.setAttribute("role", "dialog"); d.setAttribute("aria-label", "Analytics consent"); d.setAttribute("aria-describedby", "consent-t");
    var p = document.createElement("p"); p.id = "consent-t";
    p.textContent = "May we use Google Analytics to count visits? It sets cookies and is off unless you accept. ";
    var a = document.createElement("a"); a.href = "/privacy"; a.textContent = "Privacy"; p.appendChild(a);
    function close() { document.removeEventListener("keydown", esc); d.remove(); if (back && back.focus && document.contains(back)) back.focus(); }
    function esc(e) { if (e.key === "Escape") close(); } // Escape hides it for now without recording a choice
    function btn(label, primary, fn) {
      var b = document.createElement("button"); b.type = "button"; b.textContent = label; if (primary) b.className = "p";
      b.onclick = function () { fn(); close(); }; return b;
    }
    var row = document.createElement("div"); row.className = "row";
    var yes = btn("Accept", true, function () { set("granted"); load(); }), no = btn("Decline", false, function () { set("denied"); });
    row.appendChild(yes); row.appendChild(no); d.appendChild(p); d.appendChild(row);
    document.addEventListener("keydown", esc);
    document.body.appendChild(d);
    // do not steal focus from someone already typing or navigating; only take it when nothing is focused
    if (!back || back === document.body) yes.focus({ preventScroll: true });
  }
  document.addEventListener("click", function (e) { // any link/button with data-consent-reset reopens the choice
    var t = e.target; if (t && t.closest && t.closest("[data-consent-reset]")) { e.preventDefault(); try { localStorage.removeItem(K); } catch (x) {} location.reload(); }
  });
  var c = get();
  if (c === "granted") load(); else if (c !== "denied") banner();
})();
