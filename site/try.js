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
  function unlock() { var s = $("step2"); s.classList.remove("locked"); s.removeAttribute("inert"); s.removeAttribute("aria-disabled"); }
  function busy(btn, on, label) { if (!btn) return; if (on) { btn.dataset.label = btn.textContent; btn.textContent = label; } else if (btn.dataset.label) { btn.textContent = btn.dataset.label; } btn.disabled = on; }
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
    busy($("cls-btn"), true, "Thinking…");
    Promise.all([api("POST", "/v1/classify", { text: text }), loadTax()]).then(function (r) {
      cls = r[0];
      say("m-classify", "");
      unlock();
      $("f-variant").value = cls.variant;
      syncClass(cls.variant, cls.task_type, cls.subtype);
      $("suggest").textContent = "We think this is " + (cls.variant === "code" ? "coding work" : "everyday work") + ": " + cls.task_type.replace(/-/g, " ") + (cls.subtype && cls.subtype !== "other" ? " / " + cls.subtype.replace(/-/g, " ") : "") + " (" + cls.confidence + " confidence). Change it below if that is wrong.";
      var reduce = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
      $("step2").scrollIntoView({ behavior: reduce ? "auto" : "smooth", block: "nearest" });
    }).catch(function (err) { say("m-classify", err.message, "err"); }).then(function () { busy($("cls-btn"), false); });
  });
  $("f-variant").addEventListener("change", function () { loadTax().then(function () { syncClass($("f-variant").value, "", ""); }); });
  $("f-task").addEventListener("change", function () { syncClass($("f-variant").value, $("f-task").value, ""); });
  var fromReportLink = false;
  // Deep link from the State page: /try?variant=code&task=refactor opens step 2 with that kind of task selected.
  (function () {
    var q = new URLSearchParams(location.search), v = q.get("variant"), t = q.get("task");
    if ((v !== "code" && v !== "normal") || !t) return;
    loadTax().then(function (x) {
      if (!x.variants[v] || x.variants[v].task_types.indexOf(t) < 0) return;
      unlock();
      fromReportLink = true;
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
    busy($("ask"), true, "Looking…");
    api("GET", "/v1/preflight?" + q).then(function (d) {
      say("m-ask", "");
      var box = $("answer"); box.replaceChildren(); box.hidden = false;
      var ds = d.data_status;
      if (ds) box.appendChild(el("p", { class: "m", text: ds.note + " Reports: " + ds.reports + ", senders: " + ds.senders + ", checked from git: " + ds.git_checked + "." }));
      if (!d.models || !d.models.length) {
        var pr = d.progress || {};
        box.appendChild(el("p", { text: "No results for this kind of task yet. That is normal while Ondorio is new: go ahead with your own judgement, then record how it went in step 3." }));
        if (pr.needed > 0) {
          box.appendChild(el("p", { class: "m", text: pr.contributors + " of " + pr.needed + " contributors needed to list this kind of task on the State page (keyless cards are not counted)." }));
          box.appendChild(el("progress", { max: String(pr.needed), value: String(pr.contributors) }));
        }
        box.appendChild(el("p", {}, el("a", { class: "btn", href: "#t3", text: "Record how yours went" })));
        return;
      }
      box.appendChild(el("p", { class: "m", text: "Confidence: " + d.confidence + ". Matched on " + (d.match && d.match.level ? d.match.level : "task") + ". A model gets a success rate and a rank only from 3 reports with a known outcome, from at least 2 senders." }));
      var ol = el("ol", { class: "rank" });
      d.models.forEach(function (m, i) {
        var lo = Math.round(m.ci_lo * 100), hi = Math.round(m.ci_hi * 100), ok = Math.round(m.success * 100);
        // same floor as the server's pages (ModelRow.Ranked)
        var known = m.n - m.n_unknown, ranked = known >= 3 && m.n_independent + Math.min(m.n_anonymous, 1) >= 2;
        var head = el("div", { class: "head" }, el("span", { class: "rk", text: ranked ? String(i + 1) : "–" }), el("h3", { text: m.model }),
          ranked ? el("span", { class: "big", text: String(ok) }, el("small", { text: "%" })) : el("span", { class: "badge warn", text: "too few to rank" }));
        var li = el("li", {}, head);
        if (ranked) {
          var ib = el("div", { class: "ib", role: "img", "aria-label": "Success " + ok + " percent, 95% interval " + lo + " to " + hi + " percent" }, el("span", { class: "ib-range" }), el("span", { class: "ib-pt" }));
          ib.firstChild.style.left = lo + "%"; ib.firstChild.style.width = Math.max(hi - lo, 1) + "%"; ib.lastChild.style.left = ok + "%";
          li.appendChild(ib);
        }
        li.appendChild(el("p", { class: "facts" }, el("span", { text: "Reports: " + m.n + ", known outcome: " + known }), el("span", { text: m.n_independent + " independent contributors" }),
          ranked ? el("span", { text: "95% interval " + lo + "–" + hi + "%" }) : null,
          el("span", { text: m.cost_p50_usd == null ? "Cost: not reported" : "Median cost: $" + m.cost_p50_usd.toFixed(2) + ", reported on " + m.cost_n + " of " + m.n })));
        ol.appendChild(li);
      });
      box.appendChild(ol);
      (d.approaches || []).forEach(function (a) { box.appendChild(el("p", { class: "m", text: "Tends to work: " + a.desc })); });
      (d.pitfalls || []).forEach(function (a) { box.appendChild(el("p", { class: "m", text: "Watch out for: " + a.desc })); });
    }).catch(function (err) { say("m-ask", err.message, "err"); }).then(function () { busy($("ask"), false); });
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
    var fe = $("e-model");
    fe.hidden = true; $("f-model").removeAttribute("aria-invalid");
    if (!/^[a-z0-9][a-z0-9._:\/@-]{1,63}$/.test(model)) {
      fe.textContent = "Enter the model you used, for example gpt-5 or claude-sonnet-5-5.";
      fe.hidden = false; $("f-model").setAttribute("aria-invalid", "true"); $("f-model").focus();
      return;
    }
    var variant = $("f-variant").value;
    var card = { v: 2, variant: variant, task_type: $("f-task").value, model: model, harness: $("f-tool").value, self_outcome: $("f-result").value, size: SIZE[$("f-size").value] || "M" };
    if (fromReportLink) card.prompted_by = "report_link";
    if ($("f-sub").value) card.subtype = $("f-sub").value;
    if (variant === "code") card.stack = ["unknown"];
    var mins = parseFloat($("f-mins").value);
    if (mins > 0 && mins < 1440) card.duration_s = Math.round(mins * 60);
    say("m-record", "Saving…");
    busy($("rec-btn"), true, "Saving…");
    // a key the server no longer knows (401) is dropped once and replaced, so the report still goes through
    function send(key, retry) {
      return api("POST", "/v1/receipts", card, key).then(function (r) { return [key, r]; }, function (err) {
        if (err.status === 401 && retry) { try { localStorage.removeItem(KEY); } catch (e) { /* ignore */ } return deviceKey().then(function (k) { return send(k, false); }); }
        throw err;
      });
    }
    deviceKey().then(function (key0) {
      return send(key0, true).then(function (kr) {
        var key = kr[0], r = kr[1];
        var sig = {}, any = false;
        if (variant === "normal") {
          var used = $("f-used").value;
          if (used) { sig.accepted = used !== "no"; any = true; if (used === "edited") sig.edited = 0.25; if (used === "rewrote") sig.edited = 0.75; if (used === "yes") sig.edited = 0.05; }
          if ($("f-reused").checked) { sig.reused = true; any = true; }
        }
        return (any ? api("POST", "/v1/outcomes", Object.assign({ receipt_id: r.receipt_id, source: "agent" }, sig), key) : Promise.resolve()).then(function () { return r; });
      });
    }).then(function (r) {
      say("m-record", "Recorded anonymously. Thank you: your answer helps the next person. ", "ok");
      $("m-record").appendChild(el("a", { href: "/me", text: "See your contributions →" }));
      // keep the kind of task, model and tool so a second report is one click; clear only what belongs to this one
      $("f-mins").value = ""; $("f-used").value = ""; $("f-reused").checked = false;
    }).catch(function (err) { say("m-record", err.message, "err"); }).then(function () { busy($("rec-btn"), false); });
  });
})();
