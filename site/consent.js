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
    var d = document.createElement("div");
    d.setAttribute("role", "dialog"); d.setAttribute("aria-label", "Analytics consent");
    d.style.cssText = "position:fixed;left:12px;right:12px;bottom:12px;max-width:560px;margin:0 auto;background:#12161b;color:#e8edf2;border:1px solid #2b3540;border-radius:12px;padding:14px 16px;font:14px/1.5 system-ui,sans-serif;z-index:9999;box-shadow:0 8px 30px rgba(0,0,0,.4)";
    var p = document.createElement("p"); p.style.margin = "0 0 10px";
    p.textContent = "May we use Google Analytics to count visits? It sets cookies and is off unless you accept. ";
    var a = document.createElement("a"); a.href = "/privacy"; a.textContent = "Privacy"; a.style.color = "#45e0a0"; p.appendChild(a);
    function btn(label, primary, fn) {
      var b = document.createElement("button"); b.type = "button"; b.textContent = label;
      b.style.cssText = "cursor:pointer;font:600 14px system-ui,sans-serif;padding:8px 14px;border-radius:8px;margin-right:8px;border:1px solid #45e0a0;" + (primary ? "background:#45e0a0;color:#04130d" : "background:transparent;color:#e8edf2");
      b.onclick = function () { fn(); d.remove(); }; return b;
    }
    d.appendChild(p);
    d.appendChild(btn("Accept", true, function () { set("granted"); load(); }));
    d.appendChild(btn("Decline", false, function () { set("denied"); }));
    document.body.appendChild(d);
  }
  document.addEventListener("click", function (e) { // any link/button with data-consent-reset reopens the choice
    var t = e.target; if (t && t.closest && t.closest("[data-consent-reset]")) { e.preventDefault(); try { localStorage.removeItem(K); } catch (x) {} location.reload(); }
  });
  var c = get();
  if (c === "granted") load(); else if (c !== "denied") banner();
})();
