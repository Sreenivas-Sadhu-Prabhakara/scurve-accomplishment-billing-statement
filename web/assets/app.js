/* SCurve — the local interface.
 *
 * Every figure is worked out in the Go package behind /api. This file reads the
 * answers and draws them. The one thing it does with money is format it, and it
 * does that with integer centavos and integer basis points — never a floating
 * point number — so a peso figure on screen is exact, the same way the exported
 * CSV (built in Go) is exact.
 *
 * Everything is built with createElement and textContent, never innerHTML: an
 * item description or a note is whatever the operator typed and it enters the
 * page as text, never as markup. */
(function () {
  "use strict";

  var SVGNS = "http://www.w3.org/2000/svg";

  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function svg(tag, attrs) {
    var n = document.createElementNS(SVGNS, tag);
    if (attrs) Object.keys(attrs).forEach(function (k) { n.setAttribute(k, attrs[k]); });
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function byId(id) { return document.getElementById(id); }

  function flash(msg, level) {
    var box = byId("flash");
    box.textContent = msg || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !msg;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  /* ---------- exact integer formatting ---------- */

  function group(intStr) {
    if (intStr.length <= 3) return intStr;
    var lead = intStr.length % 3 || 3, out = intStr.slice(0, lead);
    for (var i = lead; i < intStr.length; i += 3) out += "," + intStr.slice(i, i + 3);
    return out;
  }
  // centavos (integer) -> "1,234,567.89"
  function money(c) {
    var neg = c < 0; if (neg) c = -c;
    var whole = Math.floor(c / 100), cents = c % 100;
    var s = group(String(whole)) + "." + (cents < 10 ? "0" + cents : String(cents));
    return (neg ? "-" : "") + s;
  }
  function peso(c) { return (state && state.project.currency ? state.project.currency : "PHP") + " " + money(c); }
  // basis points (integer) -> "12.8" (percent, trailing zeros trimmed)
  function pct(bips) {
    var neg = bips < 0; if (neg) bips = -bips;
    var whole = Math.floor(bips / 100), frac = bips % 100, s = String(whole);
    if (frac) { var f = (frac < 10 ? "0" + frac : String(frac)).replace(/0+$/, ""); s += "." + f; }
    return (neg ? "-" : "") + s;
  }
  // milliunits (integer) -> "150.25"
  function qty(m) {
    var neg = m < 0; if (neg) m = -m;
    var whole = Math.floor(m / 1000), frac = m % 1000, s = String(whole);
    if (frac) { var f = ("00" + frac).slice(-3).replace(/0+$/, ""); s += "." + f; }
    return (neg ? "-" : "") + s;
  }

  function api(method, path, body) {
    var opts = { method: method, headers: {} };
    if (body !== undefined) { opts.headers["Content-Type"] = "application/json"; opts.body = JSON.stringify(body); }
    return fetch(path, opts).then(function (res) {
      var type = res.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!res.ok) throw new Error("the tool returned " + res.status);
        return res.text();
      }
      return res.json().then(function (p) {
        if (!res.ok) throw new Error((p && p.error) || ("the tool returned " + res.status));
        return p;
      });
    });
  }

  var state = null;

  function load() {
    return api("GET", "api/state").then(function (s) { state = s; render(); }).catch(fail);
  }

  /* ---------- tabs ---------- */
  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      var panel = byId("panel-" + b.getAttribute("data-tab"));
      if (panel) panel.hidden = !on;
    });
    flash("");
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });

  /* ---------- render everything ---------- */
  function render() {
    if (!state) return;
    byId("data-file").textContent = state.dataFile;
    byId("data-file-full").textContent = state.dataFile;
    renderContract();
    renderSources();
    renderBOQ();
    renderBillingForm();
    renderBillings();
    renderScurve();
  }

  /* ---------- contract ---------- */
  function renderContract() {
    var p = state.project;
    byId("pr-name").value = p.name || "";
    byId("pr-contract-id").value = p.contractId || "";
    byId("pr-contractor").value = p.contractor || "";
    byId("pr-agency").value = p.agency || "";
    byId("pr-kind").value = p.government ? "gov" : "private";
    byId("pr-advertised").value = p.advertisedDate || "";
    byId("pr-retention").value = pct(p.retentionBips);
    byId("pr-release").value = pct(p.retentionReleaseAtBips);
    byId("pr-currency").value = p.currency || "PHP";
    byId("pr-advance").value = p.advanceAmount ? money(p.advanceAmount).replace(/,/g, "") : "";
    byId("pr-warranty").value = p.warrantyBips ? pct(p.warrantyBips) : "";
    byId("pr-confirmed").checked = !!p.confirmed;

    var law = byId("pr-law");
    clear(law);
    law.className = "note law";
    if (!p.government) {
      law.appendChild(el("span", null, "A private contract: the contract's own terms govern. The default figures below are only a starting point."));
    } else if (!state.project.governingLawKnown) {
      law.appendChild(el("span", null, "Enter the advertisement date to decide whether RA 12009 (advertised on or after " + state.defaults.ra12009Start + ") or the old RA 9184 applies."));
    } else {
      law.appendChild(el("span", null, "Governing law from the advertisement date: "));
      law.appendChild(el("strong", null, state.project.governingLaw));
      law.appendChild(el("span", null, state.project.governingLaw === "RA 12009"
        ? " — the New Government Procurement Act and its rules." : " — the earlier procurement act (advertised before " + state.defaults.ra12009Start + ")."));
    }
  }

  function renderSources() {
    var body = byId("sources-table").querySelector("tbody");
    clear(body);
    state.sources.forEach(function (s) {
      var tr = el("tr");
      tr.appendChild(el("td", null, s.rule));
      tr.appendChild(el("td", null, s.figure));
      tr.appendChild(el("td", null, s.effectiveDate || "—"));
      var st = el("td");
      var badge = el("span", "statusbadge " + (s.settled ? "settled" : "unsettled"), s.settled ? "sourced" : "unsettled");
      st.appendChild(badge);
      tr.appendChild(st);
      body.appendChild(tr);
    });
  }

  byId("project-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "api/project", {
      name: byId("pr-name").value, contractId: byId("pr-contract-id").value,
      contractor: byId("pr-contractor").value, agency: byId("pr-agency").value,
      government: byId("pr-kind").value === "gov", advertisedDate: byId("pr-advertised").value,
      currency: byId("pr-currency").value, retentionPct: byId("pr-retention").value,
      retentionReleasePct: byId("pr-release").value, advanceAmount: byId("pr-advance").value,
      warrantyPct: byId("pr-warranty").value, confirmed: byId("pr-confirmed").checked
    }).then(function (s) { state = s; render(); flash("Contract saved.", "ok"); }).catch(fail);
  });

  /* ---------- bill of quantities ---------- */
  function renderBOQ() {
    var counts = byId("boq-counts");
    clear(counts);
    counts.appendChild(countCard(String(state.items.length), "bill-of-quantities lines"));
    counts.appendChild(countCard(peso(state.contractAmount), "contract amount"));

    var host = byId("boq-list");
    clear(host);
    if (!state.items.length) {
      host.appendChild(el("p", "empty", "No lines yet. Add each item as the contract writes it; start empty and type in your own figures."));
      return;
    }
    var wrap = el("div", "tablewrap");
    wrap.tabIndex = 0;
    var table = el("table", "breakdown board");
    var thead = el("thead");
    var hr = el("tr");
    ["Item", "Description", "Unit", "Contract qty", "Unit price", "Amount", "Weight", ""].forEach(function (h, i) {
      hr.appendChild(el("th", i >= 3 && i <= 6 ? "num" : null, h));
    });
    thead.appendChild(hr);
    table.appendChild(thead);
    var body = el("tbody");
    state.items.forEach(function (it) {
      var tr = el("tr");
      tr.appendChild(el("td", "mono", it.itemNo));
      tr.appendChild(el("td", null, it.description));
      tr.appendChild(el("td", null, it.unit));
      tr.appendChild(el("td", "num", qty(it.contractQty)));
      tr.appendChild(el("td", "num", money(it.unitPrice)));
      tr.appendChild(el("td", "num", money(it.amount)));
      tr.appendChild(el("td", "num", pct(it.weightBips) + "%"));
      var acts = el("td", "num");
      var edit = el("button", null, "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { editItem(it); });
      var del = el("button", "danger", "Remove");
      del.type = "button";
      del.addEventListener("click", function () { removeItem(it); });
      acts.appendChild(edit);
      acts.appendChild(document.createTextNode(" "));
      acts.appendChild(del);
      tr.appendChild(acts);
      body.appendChild(tr);
    });
    table.appendChild(body);
    wrap.appendChild(table);
    host.appendChild(wrap);
  }

  function countCard(n, label) {
    var c = el("div", "c");
    c.appendChild(el("div", "n", n));
    c.appendChild(el("div", "l", label));
    return c;
  }

  function editItem(it) {
    byId("it-id").value = it.id;
    byId("it-no").value = it.itemNo;
    byId("it-unit").value = it.unit;
    byId("it-desc").value = it.description;
    byId("it-qty").value = qty(it.contractQty);
    byId("it-price").value = money(it.unitPrice).replace(/,/g, "");
    byId("it-submit").textContent = "Save the line";
    var la = byId("it-lookalike");
    la.hidden = true;
    if (it.billedCount > 0) {
      la.hidden = false;
      la.textContent = it.billedCount + " recorded billing(s) used this line and are frozen at the old figure. Changing it here affects only future billings; record a correction to apply a new figure to a past one.";
    }
    byId("it-no").focus();
  }

  function removeItem(it) {
    var msg = "Remove item " + it.itemNo + "?";
    if (it.billedCount > 0) msg += " " + it.billedCount + " recorded billing(s) keep their own frozen snapshot of it and will not change.";
    if (!window.confirm(msg)) return;
    api("DELETE", "api/item?id=" + encodeURIComponent(it.id)).then(load).then(function () { flash("Line removed.", "ok"); }).catch(fail);
  }

  byId("item-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "api/item", {
      id: parseInt(byId("it-id").value, 10) || 0,
      itemNo: byId("it-no").value, description: byId("it-desc").value, unit: byId("it-unit").value,
      contractQty: byId("it-qty").value, unitPrice: byId("it-price").value
    }).then(function (r) {
      if (r.lookAlike && r.lookAlike.length) {
        flash("Saved. Note a look-alike already on the bill: " + r.lookAlike.join(", ") + " — check they are not the same line typed two ways.", "bad");
      } else {
        flash("Line saved.", "ok");
      }
      resetItemForm();
      return load();
    }).catch(fail);
  });
  byId("item-form").addEventListener("reset", function () { setTimeout(resetItemForm, 0); });
  function resetItemForm() {
    byId("it-id").value = "0";
    byId("it-submit").textContent = "Add the line";
    byId("it-lookalike").hidden = true;
  }

  /* ---------- billing form ---------- */
  function latestActive() {
    if (!state.schedule.length) return null;
    return state.schedule[state.schedule.length - 1];
  }
  function billingBySeq(seq) {
    for (var i = 0; i < state.schedule.length; i++) if (state.schedule[i].seq === seq) return state.schedule[i];
    return null;
  }

  function renderBillingForm() {
    var body = byId("billing-items").querySelector("tbody");
    clear(body);
    byId("billing-noitems").hidden = state.items.length > 0;
    byId("bl-submit").disabled = state.items.length === 0;

    var sup = byId("bl-supersedes");
    var keep = sup.value;
    clear(sup);
    var opt0 = el("option", null, "New billing (not a correction)");
    opt0.value = "0";
    sup.appendChild(opt0);
    state.schedule.forEach(function (v) {
      var o = el("option", null, "Correct billing #" + v.seq + " (period " + v.periodNo + ")");
      o.value = String(v.seq);
      sup.appendChild(o);
    });
    sup.value = keep || "0";

    fillQtyInputs();
    sup.onchange = function () {
      var v = sup.value !== "0" ? billingBySeq(parseInt(sup.value, 10)) : latestActive();
      if (sup.value !== "0" && v) byId("bl-period").value = v.periodNo;
      prefillQty(v);
    };
  }

  function fillQtyInputs() {
    var body = byId("billing-items").querySelector("tbody");
    clear(body);
    state.items.forEach(function (it) {
      var tr = el("tr");
      tr.appendChild(el("td", "mono", it.itemNo + " ·"));
      var d = tr.lastChild;
      d.appendChild(el("span", "sub2", it.description));
      tr.appendChild(el("td", null, it.unit));
      tr.appendChild(el("td", "num", qty(it.contractQty)));
      var tdq = el("td");
      var inp = el("input");
      inp.type = "text";
      inp.setAttribute("inputmode", "decimal");
      inp.id = "qty-" + it.id;
      inp.setAttribute("aria-label", "Cumulative quantity for item " + it.itemNo);
      tdq.appendChild(inp);
      tr.appendChild(tdq);
      body.appendChild(tr);
    });
    prefillQty(latestActive());
  }

  function prefillQty(view) {
    var byItem = {};
    if (view) view.lines.forEach(function (ln) { byItem[ln.itemId] = ln.cumulativeQty; });
    state.items.forEach(function (it) {
      var inp = byId("qty-" + it.id);
      if (inp) inp.value = byItem[it.id] !== undefined ? qty(byItem[it.id]) : "0";
    });
  }

  byId("billing-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var cum = {};
    state.items.forEach(function (it) {
      var inp = byId("qty-" + it.id);
      cum[String(it.id)] = inp && inp.value.trim() !== "" ? inp.value.trim() : "0";
    });
    api("POST", "api/billing", {
      periodNo: parseInt(byId("bl-period").value, 10) || 0,
      periodEnding: byId("bl-ending").value,
      cumulative: cum,
      continueRetentionBeyond50: byId("bl-continue").checked,
      otherDeductions: byId("bl-other").value,
      otherDeductionsNote: byId("bl-other-note").value,
      note: byId("bl-note").value,
      supersedes: parseInt(byId("bl-supersedes").value, 10) || 0
    }).then(function () {
      flash("Billing recorded.", "ok");
      byId("bl-note").value = "";
      byId("bl-other").value = "";
      byId("bl-other-note").value = "";
      return load();
    }).catch(fail);
  });

  /* ---------- recorded billings ---------- */
  function renderBillings() {
    var host = byId("billings-list");
    clear(host);
    if (!state.schedule.length) {
      host.appendChild(el("p", "empty", "No billings recorded yet."));
      return;
    }
    state.schedule.forEach(function (v) { host.appendChild(billingCard(v)); });
  }

  function coverLine(label, value, cls) {
    var li = el("li", cls || null);
    li.appendChild(el("span", "k", label));
    li.appendChild(el("span", "amt", value));
    return li;
  }

  function billingCard(v) {
    var card = el("div", "billing" + (v.isCorrection ? " correction" : ""));
    var h = el("h4");
    h.appendChild(el("span", null, "Progress billing #" + v.periodNo));
    var stamp = el("span", "draft" + (v.draft ? "" : " ok"), v.draft ? "DRAFT — figures not confirmed" : "figures confirmed");
    h.appendChild(stamp);
    if (v.isCorrection) h.appendChild(el("span", "statusbadge unsettled", "correction of #" + v.supersedes));
    card.appendChild(h);

    var meta = el("p", "meta");
    meta.textContent = "Billing ref #" + v.seq +
      (v.periodEnding ? " · period ending " + v.periodEnding : "") +
      (v.recordedOn ? " · recorded " + v.recordedOn : "");
    card.appendChild(meta);

    var acc = el("div", "accbar");
    acc.appendChild(el("span", "big", pct(v.accomplishmentBips) + "%"));
    acc.appendChild(el("span", null, "weighted accomplishment to date"));
    if (v.hasPlanned) {
      var cls = v.scheduleStatus === "behind" ? "behind" : v.scheduleStatus === "ahead" ? "ahead" : "on";
      var word = v.scheduleStatus === "behind" ? "behind programme" : v.scheduleStatus === "ahead" ? "ahead of programme" : "on programme";
      acc.appendChild(el("span", "slip " + cls, "planned " + pct(v.plannedBips) + "% · slippage " + pct(v.slippageBips) + "% (" + word + ")"));
    }
    card.appendChild(acc);

    // the cover
    var cover = el("ul", "cover");
    cover.appendChild(coverLine("Value of work accomplished to date", peso(v.cumulativeValue)));
    cover.appendChild(coverLine("Less: advance payment recouped to date", peso(v.cumulativeRecoupment)));
    cover.appendChild(coverLine("Less: retention to date (" + pct(v.retentionRateBips) + "%)", peso(v.cumulativeRetention)));
    cover.appendChild(coverLine("Net amount earned to date", peso(v.netEarnedToDate)));
    cover.appendChild(coverLine("Less: net earned in previous billings", peso(v.previousNetEarned)));
    if (v.otherDeductions) {
      cover.appendChild(coverLine("Less: other deductions this period" + (v.otherDeductionsNote ? " (" + v.otherDeductionsNote + ")" : ""), peso(v.otherDeductions)));
    }
    cover.appendChild(coverLine("Amount due this billing", peso(v.amountDueThisBilling), "total" + (v.amountDueThisBilling < 0 ? " neg" : "")));
    card.appendChild(cover);

    (v.warnings || []).forEach(function (w) { card.appendChild(el("p", "billwarn", w)); });

    // the statement of work accomplished (line detail)
    var det = el("details");
    var sum = el("summary", null, "Statement of Work Accomplished (line detail)");
    det.appendChild(sum);
    var wrap = el("div", "tablewrap");
    wrap.tabIndex = 0;
    var table = el("table", "breakdown board");
    var thead = el("thead");
    var hr = el("tr");
    ["Item", "Unit", "Contract qty", "Unit price", "Qty to date", "% complete", "Value to date", "This period"].forEach(function (htxt, i) {
      hr.appendChild(el("th", i >= 2 ? "num" : null, htxt));
    });
    thead.appendChild(hr);
    table.appendChild(thead);
    var body = el("tbody");
    v.lines.forEach(function (ln) {
      var tr = el("tr");
      var tdi = el("td", "mono");
      tdi.appendChild(document.createTextNode(ln.itemNo));
      tdi.appendChild(el("span", "sub2", ln.description));
      tr.appendChild(tdi);
      tr.appendChild(el("td", null, ln.unit));
      tr.appendChild(el("td", "num", qty(ln.contractQty)));
      tr.appendChild(el("td", "num", money(ln.unitPrice)));
      tr.appendChild(el("td", "num", qty(ln.cumulativeQty)));
      tr.appendChild(el("td", "num", pct(ln.pctCompleteBips) + "%"));
      tr.appendChild(el("td", "num", money(ln.valueToDate)));
      tr.appendChild(el("td", "num", money(ln.valueThisPeriod)));
      body.appendChild(tr);
    });
    table.appendChild(body);
    wrap.appendChild(table);
    det.appendChild(wrap);
    card.appendChild(det);

    var exp = el("div", "btnrow swa-exports");
    exp.appendChild(dl("Download the SWA", "api/swa.csv?seq=" + v.seq));
    exp.appendChild(dl("Download the cover", "api/cover.csv?seq=" + v.seq));
    card.appendChild(exp);
    return card;
  }

  function dl(text, href) {
    var a = el("a", "btn ghost", text);
    a.href = href;
    return a;
  }

  byId("billings-print").addEventListener("click", function () { show("billings"); window.print(); });

  /* ---------- S-curve ---------- */
  function renderScurve() {
    drawPlot();
    renderSlippage();
    renderPlannedEditor();
  }

  function maxPeriod() {
    var m = 0;
    state.planned.forEach(function (p) { if (p.periodNo > m) m = p.periodNo; });
    state.schedule.forEach(function (v) { if (v.periodNo > m) m = v.periodNo; });
    return m;
  }

  function drawPlot() {
    var host = byId("curve-plot");
    clear(host);
    var maxP = maxPeriod();
    if (maxP === 0) {
      host.appendChild(el("p", "plot-empty", "Set a planned curve and record a billing to see the S-curve."));
      return;
    }
    var box = el("div", "plot");
    var W = 640, H = 320, mL = 44, mR = 16, mT = 18, mB = 34;
    var plotW = W - mL - mR, plotH = H - mT - mB;
    var s = svg("svg", { viewBox: "0 0 " + W + " " + H, role: "img", "aria-label": "Planned versus actual S-curve by period. The exact figures are in the slippage table below." });

    function x(p) { return maxP > 1 ? mL + (p - 1) / (maxP - 1) * plotW : mL + plotW / 2; }
    function y(bips) { return mT + (1 - bips / 10000) * plotH; }

    // grid + y labels at 0,25,50,75,100
    [0, 2500, 5000, 7500, 10000].forEach(function (b) {
      var yy = y(b);
      s.appendChild(svg("line", { class: "grid", x1: mL, y1: yy, x2: W - mR, y2: yy }));
      var t = svg("text", { class: "lbl", x: mL - 6, y: yy + 3, "text-anchor": "end" });
      t.textContent = (b / 100) + "%";
      s.appendChild(t);
    });
    // x axis
    s.appendChild(svg("line", { class: "axis", x1: mL, y1: y(0), x2: W - mR, y2: y(0) }));
    for (var p = 1; p <= maxP; p++) {
      var t2 = svg("text", { class: "lbl", x: x(p), y: H - mB + 16, "text-anchor": "middle" });
      t2.textContent = String(p);
      s.appendChild(t2);
    }

    // planned polyline + dots
    var plan = state.planned.slice().sort(function (a, b) { return a.periodNo - b.periodNo; });
    if (plan.length) {
      var pts = plan.map(function (pp) { return x(pp.periodNo) + "," + y(pp.plannedBips); }).join(" ");
      s.appendChild(svg("polyline", { class: "planned", points: pts }));
      plan.forEach(function (pp) { s.appendChild(svg("circle", { class: "dot-planned", cx: x(pp.periodNo), cy: y(pp.plannedBips), r: 3 })); });
    }
    // actual polyline from the schedule (period order)
    var act = state.schedule.slice().sort(function (a, b) { return a.periodNo - b.periodNo; });
    if (act.length) {
      var apts = act.map(function (v) { return x(v.periodNo) + "," + y(v.accomplishmentBips); }).join(" ");
      s.appendChild(svg("polyline", { class: "actual", points: apts }));
      act.forEach(function (v) { s.appendChild(svg("circle", { class: "dot-actual", cx: x(v.periodNo), cy: y(v.accomplishmentBips), r: 3.5 })); });
    }
    // legend
    var lp = svg("text", { class: "legend", x: mL + 4, y: mT + 4 });
    lp.textContent = "— actual   - - planned   (x: period, y: % of contract)";
    s.appendChild(lp);

    box.appendChild(s);
    host.appendChild(box);
  }

  function renderSlippage() {
    var body = byId("slippage-table").querySelector("tbody");
    clear(body);
    var plannedBy = {};
    state.planned.forEach(function (p) { plannedBy[p.periodNo] = p; });
    var rows = state.schedule;
    byId("slippage-empty").hidden = rows.length > 0;
    rows.forEach(function (v) {
      var tr = el("tr");
      var pp = plannedBy[v.periodNo];
      tr.appendChild(el("td", null, "Period " + v.periodNo + (pp && pp.label ? " · " + pp.label : "")));
      tr.appendChild(el("td", "num", v.hasPlanned ? pct(v.plannedBips) + "%" : "—"));
      tr.appendChild(el("td", "num", pct(v.accomplishmentBips) + "%"));
      if (v.hasPlanned) {
        tr.appendChild(el("td", "num " + (v.slippageBips < 0 ? "slip-behind" : v.slippageBips > 0 ? "slip-ahead" : ""), pct(v.slippageBips) + "%"));
        tr.appendChild(el("td", null, v.scheduleStatus === "behind" ? "behind programme" : v.scheduleStatus === "ahead" ? "ahead of programme" : "on programme"));
      } else {
        tr.appendChild(el("td", "num", "—"));
        tr.appendChild(el("td", null, "no planned figure for this period"));
      }
      body.appendChild(tr);
    });
  }

  function renderPlannedEditor() {
    var body = byId("planned-edit").querySelector("tbody");
    clear(body);
    var plan = state.planned.slice().sort(function (a, b) { return a.periodNo - b.periodNo; });
    if (!plan.length) {
      var tr0 = el("tr");
      var td0 = el("td");
      td0.colSpan = 4;
      td0.appendChild(el("span", "empty", "No planned curve yet. Add a period below."));
      tr0.appendChild(td0);
      body.appendChild(tr0);
    }
    plan.forEach(function (pp) {
      var tr = el("tr");
      tr.appendChild(el("td", "num", pp.periodNo));
      tr.appendChild(el("td", null, pp.label || "—"));
      tr.appendChild(el("td", "num", pct(pp.plannedBips) + "%"));
      var acts = el("td", "num");
      var edit = el("button", null, "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () {
        byId("pl-period").value = pp.periodNo;
        byId("pl-label").value = pp.label || "";
        byId("pl-pct").value = pct(pp.plannedBips);
      });
      var del = el("button", "danger", "Remove");
      del.type = "button";
      del.addEventListener("click", function () { savePlanned(plan.filter(function (q) { return q.periodNo !== pp.periodNo; })); });
      acts.appendChild(edit);
      acts.appendChild(document.createTextNode(" "));
      acts.appendChild(del);
      tr.appendChild(acts);
      body.appendChild(tr);
    });
  }

  byId("pl-add").addEventListener("click", function () {
    var period = parseInt(byId("pl-period").value, 10);
    if (!period || period < 1) { flash("Enter a period number.", "bad"); return; }
    var next = state.planned.filter(function (p) { return p.periodNo !== period; });
    next.push({ periodNo: period, label: byId("pl-label").value, plannedPct: byId("pl-pct").value });
    savePlanned(next.map(function (p) { return { periodNo: p.periodNo, label: p.label, plannedPct: p.plannedPct !== undefined ? p.plannedPct : pct(p.plannedBips) }; }));
  });

  function savePlanned(points) {
    api("PUT", "api/planned", { points: points.map(function (p) {
      return { periodNo: p.periodNo, label: p.label || "", plannedPct: p.plannedPct !== undefined ? p.plannedPct : pct(p.plannedBips) };
    }) }).then(function (s) {
      state = s; render();
      byId("pl-period").value = ""; byId("pl-label").value = ""; byId("pl-pct").value = "";
      flash("Planned curve updated.", "ok");
    }).catch(fail);
  }

  load();
})();
