// "Your contributions": reads GET /v1/me with the anonymous key kept in this browser (the same one Try it uses).
// Every dynamic value is set with textContent; nothing is parsed as HTML.
(function () {
  "use strict";
  var KEY = "ondorio.device_key";
  var root = document.getElementById("me-root");
  if (!root) return;

  function el(tag, attrs) {
    var e = document.createElement(tag);
    Object.keys(attrs || {}).forEach(function (k) { if (k === "text") e.textContent = attrs[k]; else e.setAttribute(k, attrs[k]); });
    for (var i = 2; i < arguments.length; i++) { var c = arguments[i]; if (c != null) e.appendChild(typeof c === "string" ? document.createTextNode(c) : c); }
    return e;
  }
  function show() { root.replaceChildren.apply(root, arguments); }
  function callout(text, link) {
    var c = el("div", { class: "callout" }, el("p", { text: text }));
    if (link) c.appendChild(el("p", {}, el("a", { href: link[0], text: link[1] })));
    return c;
  }
  function api(method, path, body, key) {
    return fetch(path, { method: method, headers: { "content-type": "application/json", authorization: "Bearer " + key }, body: body ? JSON.stringify(body) : undefined }).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (j) {
        if (!r.ok) { var e = new Error(j.error || ("Request failed (" + r.status + ")")); e.status = r.status; throw e; }
        return j;
      });
    });
  }

  var key = null;
  try { key = localStorage.getItem(KEY); } catch (e) { /* storage blocked */ }
  if (!key) {
    show(callout("This browser has not sent a report yet, so there is nothing to show.", ["/try", "Report one with Try it"]));
    return;
  }

  function status(r) {
    if (/^set aside/.test(r.why)) return ["set aside", "danger"];
    if (r.over_cap) return ["over the limit", "info"];
    if (r.counts) return /reduced weight/.test(r.why) ? ["counts, reduced weight", "info"] : ["counts", "ok"];
    return r.needs_outcome ? ["needs an outcome", "warn"] : ["waiting for evidence", "warn"];
  }
  function tile(label, value, hint) {
    return el("li", { class: "tile" }, el("span", { class: "tl", text: label }), el("span", { class: "tv", text: String(value) }), el("span", { class: "th", text: hint }));
  }

  function report(r, box, btns, value) {
    btns.forEach(function (b) { b.disabled = true; });
    var body = { receipt_id: r.receipt_id, source: "agent" };
    if (r.variant === "code") body.committed = value; else body.accepted = value;
    api("POST", "/v1/outcomes", body, key).then(function (d) {
      box.replaceChildren(el("span", { class: "badge ok", text: d.not_used ? "Kept, not used: a stronger source already decides" : "Thanks, outcome recorded" }));
    }).catch(function (err) {
      btns.forEach(function (b) { b.disabled = false; });
      box.appendChild(el("span", { class: "msg err", role: "alert", text: err.message }));
    });
  }
  function action(r) {
    var box = el("div", { class: "act" });
    var q = r.variant === "code" ? "Was the work committed?" : "Did you use the result?";
    var yes = el("button", { type: "button", class: "sm", text: "Yes" }), no = el("button", { type: "button", class: "sm", text: "No" });
    yes.addEventListener("click", function () { report(r, box, [yes, no], true); });
    no.addEventListener("click", function () { report(r, box, [yes, no], false); });
    box.appendChild(el("span", { class: "m", text: q }));
    box.appendChild(yes); box.appendChild(no);
    if (r.variant === "code") box.appendChild(el("span", { class: "m", text: "Counts as a reported result, not a git-checked one." }));
    return box;
  }

  // There is no editing: a wrong report is deleted and sent again.
  function remover(r) {
    var box = el("div", { class: "act" });
    var del = el("button", { type: "button", class: "sm", text: "Delete this report" });
    del.addEventListener("click", function () {
      if (!window.confirm("Delete this report and its outcomes? This cannot be undone.")) return;
      del.disabled = true;
      api("DELETE", "/v1/receipts/" + encodeURIComponent(r.receipt_id), null, key).then(function () {
        window.location.reload();
      }).catch(function (err) {
        del.disabled = false;
        box.appendChild(el("span", { class: "msg err", role: "alert", text: err.message }));
      });
    });
    box.appendChild(del);
    return box;
  }

  api("GET", "/v1/me", null, key).then(function (d) {
    var s = d.summary || {}, rc = d.receipts || {};
    var weight = Math.round((d.weight || 0) * 100) + "% weight";
    var ramp = s.marked_down ? weight + " because many recent reports were set aside" : s.full_weight_in_days > 0 ? weight + ", full in " + s.full_weight_in_days + " days" : "full weight";
    var head = el("p", { class: "fresh" }, el("span", { text: "Your device" }), el("span", { text: "registered " + d.registered }), el("span", { text: "counts at " + ramp }));
    var tiles = el("ul", { class: "tiles" },
      tile("Total reports", rc.total || 0, (rc.live || 0) + " live, " + (rc.imported || 0) + " imported"),
      tile("Counting", s.counting || 0, "carry weight in results"),
      tile("Waiting", s.waiting || 0, "need an outcome or git evidence"),
      tile("Set aside", s.set_aside || 0, "kept, never counted"));
    if (s.over_cap) tiles.appendChild(tile("Over the limit", s.over_cap, "in the report count, add no weight"));
    var list = el("ul", { class: "rcpts" });
    (d.recent || []).forEach(function (r) {
      var st = status(r);
      var li = el("li", {}, el("div", { class: "head" },
        el("strong", { text: r.task_type.replace(/-/g, " ") + " · " + r.model }),
        el("span", { class: "m", text: r.recorded + (r.imported ? " · imported" : "") }),
        el("span", { class: "badge " + st[1], text: st[0] })),
        el("p", { text: r.why }));
      if (r.needs_outcome) li.appendChild(action(r));
      li.appendChild(remover(r));
      list.appendChild(li);
    });
    show(head, tiles, el("h2", { text: "Latest " + (d.recent || []).length + " reports" }), (d.recent || []).length ? list : callout("No reports yet."),
      el("p", { class: "note", text: d.note || "" }));
  }).catch(function (err) {
    show(err.status === 401 ? callout("The key stored in this browser is not known to Ondorio.", ["/try", "Report one with Try it to get a new one"]) : callout("Could not load your contributions: " + err.message));
  });
})();
