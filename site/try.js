// Ondorio "Try it": classify a task, see what has worked, record how it went. No account; one random key kept in this browser.
(function () {
  "use strict";
  var $ = function (id) { return document.getElementById(id); };
  var KEY = "ondorio.device_key";
  var tax = null, cls = null;

  function el(tag, attrs) {
    var e = document.createElement(tag);
    Object.keys(attrs || {}).forEach(function (k) { if (k === "text") e.textContent = attrs[k]; else e.setAttribute(k, attrs[k]); });
    for (var i = 2; i < arguments.length; i++) { var c = arguments[i]; if (c != null) e.appendChild(typeof c === "string" ? document.createTextNode(c) : c); }
    return e;
  }
  function say(id, msg, kind) { var n = $(id); n.textContent = msg; n.className = "msg " + (kind || ""); n.hidden = !msg; }
  function api(method, path, body, key) {
    var h = { "content-type": "application/json" };
    if (key) h.authorization = "Bearer " + key;
    return fetch(path, { method: method, headers: h, body: body ? JSON.stringify(body) : undefined }).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (j) {
        if (!r.ok) { var e = new Error(j.error || ("Request failed (" + r.status + ")")); e.status = r.status; throw e; }
        return j;
      });
    });
  }
  function fill(sel, values, current) {
    sel.replaceChildren();
    values.forEach(function (v) { var o = el("option", { value: v, text: v.replace(/-/g, " ") }); if (v === current) o.selected = true; sel.appendChild(o); });
  }
  function loadTax() {
    if (tax) return Promise.resolve(tax);
    return api("GET", "/v1/taxonomy").then(function (t) { tax = t; return t; });
  }
  function syncClass(variant, task, sub) {
    var v = tax.variants[variant];
    fill($("f-task"), v.task_types, task);
    fill($("f-sub"), ["", ...((v.subtypes[$("f-task").value]) || [])].filter(function (x, i) { return i === 0 || x; }), sub);
    $("f-sub").options[0].text = "not sure";
  }

  // Step 1: classify
  $("classify-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var text = $("f-text").value.trim();
    if (text.length < 3) return say("m-classify", "Describe the task in a few words.", "err");
    say("m-classify", "Thinking…");
    Promise.all([api("POST", "/v1/classify", { text: text }), loadTax()]).then(function (r) {
      cls = r[0];
      say("m-classify", "");
      $("step2").hidden = false;
      $("f-variant").value = cls.variant;
      syncClass(cls.variant, cls.task_type, cls.subtype);
      $("suggest").textContent = "We think this is " + (cls.variant === "code" ? "coding work" : "everyday (non-code) work") + ": " + cls.task_type.replace(/-/g, " ") + (cls.subtype && cls.subtype !== "other" ? " / " + cls.subtype.replace(/-/g, " ") : "") + " (" + cls.confidence + " confidence). Change it below if that is wrong.";
      $("step2").scrollIntoView({ behavior: "smooth", block: "nearest" });
    }).catch(function (err) { say("m-classify", err.message, "err"); });
  });
  $("f-variant").addEventListener("change", function () { loadTax().then(function () { syncClass($("f-variant").value, "", ""); }); });
  $("f-task").addEventListener("change", function () { syncClass($("f-variant").value, $("f-task").value, ""); });
  // Deep link from the State page: /try?variant=code&task=refactor opens step 2 with that kind of task selected.
  (function () {
    var q = new URLSearchParams(location.search), v = q.get("variant"), t = q.get("task");
    if ((v !== "code" && v !== "normal") || !t) return;
    loadTax().then(function (x) {
      if (!x.variants[v] || x.variants[v].task_types.indexOf(t) < 0) return;
      $("step2").hidden = false;
      $("f-variant").value = v;
      syncClass(v, t, "");
      $("suggest").textContent = "Pre-selected from the State page: " + t.replace(/-/g, " ") + ". Change it below if that is wrong.";
    }).catch(function () { /* the form still works without it */ });
  })();

  // Step 2: what has worked
  $("ask").addEventListener("click", function () {
    var q = new URLSearchParams({ variant: $("f-variant").value, task_type: $("f-task").value });
    if ($("f-sub").value) q.set("subtype", $("f-sub").value);
    say("m-ask", "Looking…");
    api("GET", "/v1/preflight?" + q).then(function (d) {
      say("m-ask", "");
      var box = $("answer"); box.replaceChildren(); box.hidden = false;
      if (!d.models || !d.models.length) {
        box.appendChild(el("p", { text: "No usable data for this kind of work yet. That is normal while Ondorio is new. Go ahead with your own judgement, then record how it went below: that is how this answer gets better." }));
        return;
      }
      box.appendChild(el("p", { text: "Confidence: " + d.confidence + ". Matched on " + (d.match && d.match.level ? d.match.level : "task") + ". Based on " + d.sample.receipts + " receipts." }));
      var tb = el("table", {}, el("thead", {}, el("tr", {}, el("th", { text: "Model" }), el("th", { text: "Worked" }), el("th", { text: "Range" }), el("th", { text: "Contributors" }))), el("tbody", {}));
      d.models.forEach(function (m) {
        tb.lastChild.appendChild(el("tr", {}, el("td", { text: m.model }), el("td", { text: Math.round(m.success * 100) + "%" }), el("td", { text: Math.round(m.ci_lo * 100) + "–" + Math.round(m.ci_hi * 100) + "%" }), el("td", { text: String(m.n_independent) })));
      });
      box.appendChild(tb);
      (d.approaches || []).forEach(function (a) { box.appendChild(el("p", { class: "m", text: "Tends to work: " + a.desc })); });
      (d.pitfalls || []).forEach(function (a) { box.appendChild(el("p", { class: "m", text: "Watch out for: " + a.desc })); });
    }).catch(function (err) { say("m-ask", err.message, "err"); });
  });

  // Step 3: record
  function deviceKey() {
    var k = null;
    try { k = localStorage.getItem(KEY); } catch (e) { /* storage blocked */ }
    if (k) return Promise.resolve(k);
    return api("POST", "/v1/devices").then(function (d) { try { localStorage.setItem(KEY, d.device_key); } catch (e) { /* ignore */ } return d.device_key; });
  }
  var SIZE = { small: "S", medium: "M", large: "L", huge: "XL" };
  $("record-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var model = $("f-model").value.trim().toLowerCase().replace(/\s+/g, "-");
    if (!/^[a-z0-9][a-z0-9._:\/@-]{1,63}$/.test(model)) return say("m-record", "Enter the model you used, for example gpt-5 or claude-sonnet-5-5.", "err");
    var variant = $("f-variant").value;
    var card = { v: 2, variant: variant, task_type: $("f-task").value, model: model, harness: $("f-tool").value, self_outcome: $("f-result").value, size: SIZE[$("f-size").value] || "M" };
    if ($("f-sub").value) card.subtype = $("f-sub").value;
    if (variant === "code") card.stack = ["unknown"];
    var mins = parseFloat($("f-mins").value);
    if (mins > 0 && mins < 1440) card.duration_s = Math.round(mins * 60);
    say("m-record", "Saving…");
    deviceKey().then(function (key) {
      return api("POST", "/v1/receipts", card, key).then(function (r) {
        var sig = {}, any = false;
        if (variant === "normal") {
          var used = $("f-used").value;
          if (used) { sig.accepted = used !== "no"; any = true; if (used === "edited") sig.edited = 0.5; if (used === "yes") sig.edited = 0.05; }
          if ($("f-reused").checked) { sig.reused = true; any = true; }
        }
        return (any ? api("POST", "/v1/outcomes", Object.assign({ receipt_id: r.receipt_id, source: "agent" }, sig), key) : Promise.resolve()).then(function () { return r; });
      });
    }).then(function (r) {
      say("m-record", "Thank you. Recorded anonymously (" + r.receipt_id + "). Your answer helps the next person.", "ok");
      $("record-form").reset();
    }).catch(function (err) { say("m-record", err.message, "err"); });
  });
})();
