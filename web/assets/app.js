/* Jewellery Stock, HUID & Making-Charge Biller — the local interface.
 *
 * Every rule lives in the Go package behind /api. This file reads the answers
 * and draws them; it works nothing out for itself. In particular it does NOT
 * price anything: the totals on the screen come from /api/quote, which is the
 * same arithmetic that issues the bill, so there is no second copy of the
 * money maths to drift out of step with the tested one.
 *
 * Everything is built with createElement and textContent rather than innerHTML:
 * a tag number, a HUID or a customer's name is whatever somebody typed, and it
 * goes into the page as text and never as markup. */
(function () {
  "use strict";

  /* ---------- small helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message;
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }

  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      var type = response.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!response.ok) throw new Error("the tool returned " + response.status);
        return response.text();
      }
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  /* Money and weights cross the wire as integers. These turn them into the
   * strings a human reads, and back, with no arithmetic in between: the
   * rounding happens in Go, once, where it is tested. */
  function rupees(paise) {
    var v = Number(paise) || 0;
    var sign = v < 0 ? "-" : "";
    v = Math.abs(v);
    return sign + Math.floor(v / 100) + "." + String(v % 100).padStart(2, "0");
  }
  function grams(mg) {
    var v = Number(mg) || 0;
    var sign = v < 0 ? "-" : "";
    v = Math.abs(v);
    return sign + Math.floor(v / 1000) + "." + String(v % 1000).padStart(3, "0");
  }
  function percent(bp) {
    var v = Number(bp) || 0;
    return Math.floor(v / 100) + "." + String(Math.abs(v % 100)).padStart(2, "0");
  }

  /* Decimal text to an integer, done with strings so a typed "0.07" does not
   * become a float on its way to the server. The server parses and validates
   * again; this is only so the form can send integers. */
  function toUnits(text, places) {
    var s = String(text === undefined || text === null ? "" : text).trim().replace(/[, ]/g, "");
    if (s === "") return 0;
    var negative = s.charAt(0) === "-";
    if (negative || s.charAt(0) === "+") s = s.slice(1);
    if (!/^\d*(\.\d*)?$/.test(s) || s === "" || s === ".") throw new Error('"' + text + '" is not a number');
    var parts = s.split(".");
    var frac = (parts[1] || "");
    if (frac.length > places) throw new Error('"' + text + '" has more than ' + places + " decimal places");
    while (frac.length < places) frac += "0";
    var units = parseInt((parts[0] || "0") + frac, 10);
    return negative ? -units : units;
  }
  function toPaise(text) { return toUnits(text, 2); }
  function toMg(text) { return toUnits(text, 3); }
  function toBp(text) { return toUnits(text, 2); }

  function option(value, label) {
    var o = el("option", null, label);
    o.value = value;            // always explicit: an option element with no value submits its label
    return o;
  }

  function fillSelect(select, items, placeholder) {
    var keep = select.value;
    clear(select);
    if (placeholder) {
      var p = option("", placeholder);   // explicit empty value, refused by the server
      p.disabled = true;
      select.appendChild(p);
    }
    items.forEach(function (item) { select.appendChild(option(item.value, item.label)); });
    if (keep && items.some(function (i) { return i.value === keep; })) select.value = keep;
    else if (placeholder) select.value = "";
    else if (items.length) select.value = items[0].value;
  }

  /* ---------- state the page keeps ---------- */

  var state = null;     // the last /api/state payload
  var billLines = [];   // the lines being built, before anything is recorded

  function piece(tag) {
    if (!state) return null;
    for (var i = 0; i < state.pieces.length; i++) {
      if (state.pieces[i].tag === tag) return state.pieces[i];
    }
    return null;
  }

  function huidChip(piece) {
    var s = piece.huidState;
    if (s === "recorded") return el("span", "chip rec", piece.huid);
    if (s === "not recorded") return el("span", "chip none", "not recorded");
    return el("span", "chip bad", "check: " + piece.huid);
  }

  function makingText(making) {
    if (!making || making.basis === "none" || !making.basis) return "—";
    if (making.basis === "per-gram") return "₹" + rupees(making.perGramPaise) + "/g";
    return "₹" + rupees(making.flatPaise) + " flat";
  }

  /* ---------- tabs ---------- */

  function showTab(name) {
    var buttons = document.querySelectorAll(".tabs button");
    for (var i = 0; i < buttons.length; i++) {
      buttons[i].setAttribute("aria-pressed", buttons[i].getAttribute("data-tab") === name ? "true" : "false");
    }
    ["bill", "stock", "rate", "valuation", "huid", "documents", "settings"].forEach(function (key) {
      byId("panel-" + key).hidden = key !== name;
    });
    if (name === "valuation") runValuation();
    if (name === "huid") loadHUIDs();
    if (name === "documents") runDay();
  }

  /* ---------- the state render ---------- */

  function load() {
    return api("GET", "api/state").then(function (payload) {
      state = payload;
      render();
      return payload;
    }).catch(fail);
  }

  function render() {
    byId("data-file").textContent = state.dataFile;
    byId("data-file-2").textContent = state.dataFile;
    byId("huid-note-stock").textContent = state.huidNote;
    byId("huid-note-board").textContent = state.huidNote;
    byId("layout-notice").textContent = state.layoutNotice + " Layout: " + state.layoutVersion;

    var notes = byId("load-notes");
    clear(notes);
    (state.notes || []).forEach(function (note) {
      notes.appendChild(el("p", "note", "When your data file was loaded: " + note));
    });
    if ((state.seedUpdates && state.seedUpdates.length) || state.makingGstWarning) {
      notes.appendChild(el("p", "note", "A saved figure is out of date since this tool's correction of 29 December 2026" +
        (state.seedUpdates && state.seedUpdates.length ? " (purity grades " + state.seedUpdates.map(function (u) { return u.code; }).join(", ") + ")" : "") +
        (state.makingGstWarning ? " (GST on making charges)" : "") +
        ". Open “Shop, purity & GST” to see it and take the new figure."));
    }

    // dates default to today
    ["bill-date", "r-date", "v-date", "d-day"].forEach(function (id) {
      if (!byId(id).value) byId(id).value = state.today;
    });

    renderStock();
    renderPuritySelects();
    renderRates();
    renderTaxes();
    renderPurityTable();
    renderRuleNotices();
    renderBillLines();
    renderDocuments();

    byId("s-name").value = state.shop.name || "";
    byId("s-place").value = state.shop.place || "";
    byId("s-phone").value = state.shop.phone || "";
    byId("s-gstin").value = state.shop.gstin || "";
    byId("s-bis").value = state.shop.bisRegistration || "";
    byId("v-basis").value = state.valuationBasis;
  }

  function renderStock() {
    var body = byId("stock-table").querySelector("tbody");
    clear(body);
    state.pieces.forEach(function (p) {
      var tr = el("tr");
      tr.appendChild(el("td", null, p.tag));
      tr.appendChild(el("td", null, p.description || "—"));
      tr.appendChild(el("td", null, p.purityLabel ? p.purityLabel + " (" + p.finenessPerMille + "/1000)" : p.purityCode + " — grade missing"));
      tr.appendChild(el("td", "num", grams(p.grossWeightMg)));
      tr.appendChild(el("td", "num", grams(p.stoneWeightMg)));
      tr.appendChild(el("td", "num", grams(p.netWeightMg)));
      var huidCell = el("td");
      huidCell.appendChild(huidChip(p));
      tr.appendChild(huidCell);
      tr.appendChild(el("td", "num", makingText(p.making)));
      tr.appendChild(el("td", "num", p.wastageBp ? percent(p.wastageBp) + "%" : "—"));
      var stateCell = el("td");
      stateCell.appendChild(p.sold ? el("span", "chip sold", "billed on " + p.soldOnInvoice) : el("span", "chip", "in stock"));
      tr.appendChild(stateCell);
      var actions = el("td");
      if (!p.sold) {
        var edit = el("button", "drop", "edit");
        edit.type = "button";
        edit.addEventListener("click", function () { fillPieceForm(p); });
        actions.appendChild(edit);
        var remove = el("button", "drop", "delete");
        remove.type = "button";
        remove.addEventListener("click", function () { deletePiece(p.tag); });
        actions.appendChild(remove);
      }
      tr.appendChild(actions);
      body.appendChild(tr);
    });
    byId("stock-empty").hidden = state.pieces.length > 0;
  }

  function renderPuritySelects() {
    fillSelect(byId("p-purity"), state.purities.map(function (g) {
      return { value: g.code, label: g.label + " · " + g.finenessPerMille + "/1000" + (g.confirmed ? "" : " (unconfirmed)") };
    }), "— choose the purity —");

    fillSelect(byId("r-metal"), (state.metals || []).map(function (m) {
      return { value: m, label: m };
    }), state.metals && state.metals.length ? null : "— add a purity grade first —");

    var available = state.pieces.filter(function (p) {
      return !p.sold && billLines.every(function (l) { return l.tag !== p.tag; });
    });
    fillSelect(byId("bill-add"), available.map(function (p) {
      return { value: p.tag, label: p.tag + " · " + (p.description || "piece") + " · " + grams(p.netWeightMg) + " g net" };
    }), available.length ? "— choose a piece —" : "— no unsold pieces left —");
  }

  function renderRates() {
    var body = byId("rate-table").querySelector("tbody");
    clear(body);
    state.rates.forEach(function (r) {
      var tr = el("tr");
      tr.appendChild(el("td", null, r.metal));
      tr.appendChild(el("td", null, r.effectiveOn));
      tr.appendChild(el("td", "num", "₹" + rupees(r.perGramFinePaise)));
      tr.appendChild(el("td", null, r.source || "—"));
      tr.appendChild(el("td", null, r.recordedAt));
      body.appendChild(tr);
    });

    var box = byId("rate-current");
    clear(box);
    (state.metals || []).forEach(function (metal) {
      var current = state.currentRates[metal];
      if (!current) {
        var missing = el("div", "notvalued");
        missing.appendChild(el("h4", null, "No " + metal + " rate has been entered for today or any earlier day"));
        missing.appendChild(el("p", null, "Nothing in " + metal + " can be billed or valued until you enter one. It is not priced at nought — it is refused."));
        box.appendChild(missing);
        return;
      }
      var line = el("div", "basisline");
      line.appendChild(el("strong", null, metal + ": ₹" + rupees(current.perGramFinePaise) + " per gram of fine metal, for " + current.effectiveOn));
      var list = el("div");
      Object.keys(current.atPurity).sort().forEach(function (code) {
        list.appendChild(el("span", "chip", code + " → ₹" + rupees(current.atPurity[code]) + "/g"));
        list.appendChild(document.createTextNode(" "));
      });
      line.appendChild(list);
      box.appendChild(line);
    });
  }

  /* The sanity check that catches the one dangerous typing mistake: a 22-carat
   * rate entered in the fine-metal box. The per-gram price for every grade is
   * shown as the rate is typed, before it reaches anybody's bill. */
  function renderRateCheck() {
    var box = byId("rate-check");
    clear(box);
    var metal = byId("r-metal").value;
    var paise;
    try { paise = toPaise(byId("r-rate").value); } catch (e) { return; }
    if (!paise || !metal) return;
    var line = el("div", "basisline");
    line.appendChild(el("strong", null, "At ₹" + rupees(paise) + " a gram of fine " + metal + ", a gram comes to:"));
    var list = el("div");
    state.purities.filter(function (g) { return g.metal === metal; }).forEach(function (g) {
      /* The only arithmetic in this file, and it is a preview of a rate nobody
       * has saved yet: integers throughout (at most 1e11, exact in JS), half-up
       * like the server. Every figure on an actual bill comes from Go. */
      list.appendChild(el("span", "chip", g.code + " → ₹" + rupees(Math.round(paise * g.finenessPerMille / 1000)) + "/g"));
      list.appendChild(document.createTextNode(" "));
    });
    line.appendChild(list);
    line.appendChild(el("p", null, "If one of those is the figure you were quoted, you have typed a caratage rate into the fine-metal box. Divide it back out first."));
    box.appendChild(line);
  }

  function renderTaxes() {
    var box = byId("tax-rates");
    clear(box);
    [["metal", state.taxes.metal], ["making", state.taxes.making], ["hallmarking", state.taxes.hallmarking]].forEach(function (pair) {
      var key = pair[0], rate = pair[1];
      var row = el("div", "taxrow");
      var label = el("div", "lbl", rate.label);
      if (!rate.confirmed) label.appendChild(el("span", "unver", " — unconfirmed"));
      row.appendChild(label);

      var pct = el("div", "field");
      var pctWrap = el("div", "inp has-suf");
      var pctInput = el("input");
      pctInput.type = "text";
      pctInput.inputMode = "decimal";
      pctInput.id = "tax-" + key;
      pctInput.setAttribute("aria-label", rate.label + ", per cent");
      pctInput.value = percent(rate.basisPoints);
      pctWrap.appendChild(pctInput);
      pctWrap.appendChild(el("span", "suf", "%"));
      pct.appendChild(pctWrap);
      row.appendChild(pct);

      var src = el("div", "field");
      var srcWrap = el("div", "inp");
      var srcInput = el("input");
      srcInput.type = "text";
      srcInput.id = "taxsrc-" + key;
      srcInput.setAttribute("aria-label", rate.label + ", where you got it");
      srcInput.value = rate.source || "";
      srcInput.placeholder = "notification / circular / who told you";
      srcWrap.appendChild(srcInput);
      src.appendChild(srcWrap);
      row.appendChild(src);

      var tick = el("label", "tick");
      var check = el("input");
      check.type = "checkbox";
      check.id = "taxok-" + key;
      check.checked = !!rate.confirmed;
      tick.appendChild(check);
      tick.appendChild(el("span", null, "I confirm this"));
      row.appendChild(tick);

      box.appendChild(row);
    });
  }

  // A saved figure that a correction of this tool made out of date: named,
  // dated, and taken only when the owner presses the button.
  function renderRuleNotices() {
    byId("making-gst-rule").textContent = state.makingGstRule;
    byId("making-gst-source").textContent = "Source: " + state.makingGstSource;

    var mk = byId("making-gst-warning");
    clear(mk);
    if (state.makingGstWarning) {
      var box = el("div", "note");
      box.appendChild(el("p", null, state.makingGstWarning));
      var use = el("button", "btn", "Use my goods rate (" + percent(state.taxes.metal.basisPoints) + "%) for making charges");
      use.type = "button";
      use.addEventListener("click", function () {
        var t = JSON.parse(JSON.stringify(state.taxes));
        t.making.basisPoints = t.metal.basisPoints;
        t.making.source = "same as the goods rate: " + state.makingGstSource;
        t.making.confirmed = false;
        api("PUT", "api/taxes", t)
          .then(function (payload) { state = payload; render(); flash("Saved. Tick the making rate once you have checked it.", "ok"); })
          .catch(fail);
      });
      box.appendChild(use);
      mk.appendChild(box);
    }

    var su = byId("seed-updates");
    clear(su);
    if (state.seedUpdates && state.seedUpdates.length) {
      var note = el("div", "note");
      note.appendChild(el("p", null, "Your saved purity grades include figures from this tool's old seed list, which divided the carat by 24 instead of using the BIS grade:"));
      var list = el("ul");
      state.seedUpdates.forEach(function (u) { list.appendChild(el("li", null, u.message)); });
      note.appendChild(list);
      note.appendChild(el("p", null, "Bills already issued keep the fineness they were billed at. Taking the BIS figures changes future bills and today's stock value; a grade whose figure changes comes back unconfirmed."));
      var take = el("button", "btn", "Take the BIS figures");
      take.type = "button";
      take.addEventListener("click", function () {
        api("POST", "api/purity/seed-update", {})
          .then(function (payload) { state = payload; render(); flash("Saved. Confirm each changed grade.", "ok"); })
          .catch(fail);
      });
      note.appendChild(take);
      su.appendChild(note);
    }
  }

  function renderPurityTable() {
    var body = byId("purity-table").querySelector("tbody");
    clear(body);
    state.purities.forEach(function (g) {
      var tr = el("tr");
      tr.appendChild(el("td", null, g.code));
      tr.appendChild(el("td", null, g.label));
      tr.appendChild(el("td", null, g.metal));
      tr.appendChild(el("td", "num", g.finenessPerMille));
      tr.appendChild(el("td", null, g.basis || "—"));
      var ok = el("td");
      var box = el("input");
      box.type = "checkbox";
      box.setAttribute("aria-label", "Confirm " + g.code);
      box.checked = !!g.confirmed;
      box.addEventListener("change", function () {
        api("PUT", "api/purity", { code: g.code, confirmed: box.checked, confirmOnly: true, metal: g.metal, finenessPerMille: g.finenessPerMille })
          .then(function (payload) { state = payload; render(); flash("Saved.", "ok"); })
          .catch(function (e) { box.checked = !box.checked; fail(e); });
      });
      ok.appendChild(box);
      tr.appendChild(ok);
      var actions = el("td");
      var edit = el("button", "drop", "edit");
      edit.type = "button";
      edit.addEventListener("click", function () {
        byId("g-code").value = g.code;
        byId("g-label").value = g.label;
        byId("g-metal").value = g.metal;
        byId("g-fineness").value = g.finenessPerMille;
        byId("g-basis").value = g.basis || "";
      });
      actions.appendChild(edit);
      var remove = el("button", "drop", "delete");
      remove.type = "button";
      remove.addEventListener("click", function () {
        api("DELETE", "api/purity?code=" + encodeURIComponent(g.code))
          .then(function (payload) { state = payload; render(); flash("Removed.", "ok"); }).catch(fail);
      });
      actions.appendChild(remove);
      tr.appendChild(actions);
      body.appendChild(tr);
    });
  }

  /* ---------- the bill ---------- */

  function renderBillLines() {
    var box = byId("bill-lines");
    clear(box);
    if (!billLines.length) {
      box.appendChild(el("p", "empty", "No pieces on the bill yet."));
      renderPuritySelects();
      return;
    }
    var set = el("div", "lineset");
    billLines.forEach(function (line, index) {
      var p = piece(line.tag);
      var card = el("div", "ln");

      var top = el("div", "top");
      top.appendChild(el("strong", null, line.tag + " · " + ((p && p.description) || "piece")));
      if (p) {
        top.appendChild(el("span", "w", "gross " + grams(p.grossWeightMg) + " g − " + grams(p.stoneWeightMg) + " g = net " + grams(p.netWeightMg) + " g · " + p.purityCode));
        top.appendChild(huidChip(p));
      }
      top.appendChild(el("span", "sp"));
      var drop = el("button", "drop", "remove");
      drop.type = "button";
      drop.addEventListener("click", function () {
        billLines.splice(index, 1);
        renderBillLines();
      });
      top.appendChild(drop);
      card.appendChild(top);

      var grid = el("div", "grid");
      grid.appendChild(field("Making basis", selectField(["none", "per-gram", "flat"], ["No making charge", "Per gram of charged weight", "Flat for the piece"], line.makingBasis, function (v) {
        line.makingBasis = v;
      })));
      grid.appendChild(field("Making charge ₹", textField(line.makingAmount, function (v) { line.makingAmount = v; })));
      grid.appendChild(field("Wastage %", textField(line.wastage, function (v) { line.wastage = v; })));
      grid.appendChild(field("Hallmarking charge ₹", textField(line.hallmarking, function (v) { line.hallmarking = v; })));
      card.appendChild(grid);
      set.appendChild(card);
    });
    box.appendChild(set);
    renderPuritySelects();
  }

  function field(labelText, control) {
    var wrap = el("div", "field");
    var label = el("label", null, labelText);
    label.setAttribute("for", control.id);
    wrap.appendChild(label);
    var inp = el("div", "inp");
    inp.appendChild(control);
    wrap.appendChild(inp);
    return wrap;
  }

  var controlSeq = 0;
  function textField(value, onChange) {
    var input = el("input");
    input.type = "text";
    input.inputMode = "decimal";
    input.id = "ctl-" + (controlSeq++);
    input.value = value === undefined || value === null ? "" : value;
    input.addEventListener("input", function () { onChange(input.value); });
    return input;
  }

  function selectField(values, labels, current, onChange) {
    var select = el("select");
    select.id = "ctl-" + (controlSeq++);
    values.forEach(function (v, i) { select.appendChild(option(v, labels[i])); });
    select.value = current || values[0];
    select.addEventListener("change", function () { onChange(select.value); });
    return select;
  }

  function billRequest() {
    return {
      issuedOn: byId("bill-date").value || state.today,
      customer: {
        name: byId("bill-name").value,
        place: byId("bill-place").value,
        gstin: byId("bill-gstin").value,
        phone: ""
      },
      note: byId("bill-note").value,
      lines: billLines.map(function (line) {
        var making = { basis: line.makingBasis || "none", perGramPaise: 0, flatPaise: 0 };
        var amount = toPaise(line.makingAmount);
        if (making.basis === "per-gram") making.perGramPaise = amount;
        else if (making.basis === "flat") making.flatPaise = amount;
        return {
          tag: line.tag,
          making: making,
          wastageBp: toBp(line.wastage),
          hallmarkingPaise: toPaise(line.hallmarking)
        };
      })
    };
  }

  function priceBill(path, successMessage) {
    if (!billLines.length) { flash("Add at least one piece to the bill.", "bad"); return; }
    var request;
    try { request = billRequest(); } catch (e) { fail(e); return; }
    api("POST", path, request).then(function (doc) {
      flash(successMessage, "ok");
      renderBill(doc, path === "api/invoice");
      if (path === "api/invoice") {
        billLines = [];
        load();
      }
    }).catch(fail);
  }

  function renderBill(doc, issued) {
    var box = byId("bill-result");
    clear(box);

    box.appendChild(el("h3", "sub", (issued ? "Issued: " : "Priced (nothing recorded): ") + doc.number));

    if (doc.status === "draft") {
      var draft = el("div", "draftbox");
      draft.appendChild(el("h3", null, "DRAFT — this is not a final tax invoice"));
      draft.appendChild(el("p", null, "It is recorded, and it prints, but it prints DRAFT, because:"));
      var list = el("ul");
      (doc.draftReasons || []).forEach(function (reason) { list.appendChild(el("li", null, reason)); });
      draft.appendChild(list);
      draft.appendChild(el("p", null, "Confirm each figure under “Shop, purity & GST”, then bill again."));
      box.appendChild(draft);
    } else {
      var ok = el("div", "finalbox");
      ok.appendChild(el("strong", null, "Final tax invoice. "));
      ok.appendChild(el("span", null, "Every figure it depends on was confirmed by you before it was issued."));
      box.appendChild(ok);
    }

    var totals = el("div", "totals");
    [["Goods", doc.totals.goodsValuePaise], ["Making", doc.totals.makingPaise],
     ["Hallmarking", doc.totals.hallmarkingPaise], ["GST", doc.totals.totalGstPaise]].forEach(function (pair) {
      var c = el("div", "c");
      c.appendChild(el("div", "n", "₹" + rupees(pair[1])));
      c.appendChild(el("div", "l", pair[0]));
      totals.appendChild(c);
    });
    var big = el("div", "c big");
    big.appendChild(el("div", "n", "₹" + rupees(doc.totals.totalPaise)));
    big.appendChild(el("div", "l", "Total"));
    totals.appendChild(big);
    box.appendChild(totals);

    (doc.derivations || []).forEach(function (steps, index) {
      var d = el("div", "deriv");
      d.appendChild(el("h4", null, "Line " + (index + 1) + " — " + doc.lines[index].tag + ", how it was worked out"));
      var ol = el("ol");
      steps.forEach(function (step) { ol.appendChild(el("li", null, step)); });
      d.appendChild(ol);
      box.appendChild(d);
    });

    box.appendChild(el("pre", "bill", doc.printed));
  }

  /* ---------- stock form ---------- */

  function fillPieceForm(p) {
    byId("p-tag").value = p.tag;
    byId("p-desc").value = p.description || "";
    byId("p-purity").value = p.purityCode;
    byId("p-gross").value = grams(p.grossWeightMg);
    byId("p-stone-w").value = grams(p.stoneWeightMg);
    byId("p-stone-note").value = p.stoneNote || "";
    byId("p-stone-v").value = rupees(p.stoneValuePaise);
    byId("p-huid").value = p.huid || "";
    byId("p-cost").value = rupees(p.costPaise);
    byId("p-making-basis").value = (p.making && p.making.basis) || "none";
    byId("p-making-amt").value = p.making && p.making.basis === "per-gram" ? rupees(p.making.perGramPaise)
      : p.making && p.making.basis === "flat" ? rupees(p.making.flatPaise) : "";
    byId("p-wastage").value = p.wastageBp ? percent(p.wastageBp) : "";
    byId("p-acquired").value = p.acquiredOn || "";
    byId("p-location").value = p.location || "";
    showTab("stock");
    byId("p-tag").focus();
  }

  function clearPieceForm() {
    ["p-tag", "p-desc", "p-gross", "p-stone-w", "p-stone-note", "p-stone-v",
     "p-huid", "p-cost", "p-making-amt", "p-wastage", "p-acquired", "p-location"].forEach(function (id) {
      byId(id).value = "";
    });
    byId("p-making-basis").value = "none";
    byId("p-purity").value = "";
  }

  function savePiece() {
    var basis = byId("p-making-basis").value;
    var body;
    try {
      var amount = toPaise(byId("p-making-amt").value);
      body = {
        tag: byId("p-tag").value,
        description: byId("p-desc").value,
        purityCode: byId("p-purity").value,
        grossWeightMg: toMg(byId("p-gross").value),
        stoneWeightMg: toMg(byId("p-stone-w").value),
        stoneNote: byId("p-stone-note").value,
        stoneValuePaise: toPaise(byId("p-stone-v").value),
        huid: byId("p-huid").value,
        costPaise: toPaise(byId("p-cost").value),
        wastageBp: toBp(byId("p-wastage").value),
        acquiredOn: byId("p-acquired").value,
        location: byId("p-location").value,
        making: {
          basis: basis,
          perGramPaise: basis === "per-gram" ? amount : 0,
          flatPaise: basis === "flat" ? amount : 0
        },
        recordedAt: ""
      };
    } catch (e) { fail(e); return; }
    api("PUT", "api/piece", body).then(function () {
      flash("Piece saved.", "ok");
      clearPieceForm();
      load();
    }).catch(fail);
  }

  function deletePiece(tag) {
    api("DELETE", "api/piece?tag=" + encodeURIComponent(tag))
      .then(function () { flash("Piece removed.", "ok"); load(); })
      .catch(fail);
  }

  /* ---------- valuation ---------- */

  function runValuation() {
    if (!state) return;
    api("GET", "api/valuation?asOf=" + encodeURIComponent(byId("v-date").value || state.today))
      .then(function (v) {
        var box = byId("valuation-result");
        clear(box);
        var basis = el("div", "basisline");
        basis.appendChild(el("strong", null, "As at " + v.asOf + ", " + v.basisNote));
        basis.appendChild(el("div", null, "Rounding: " + v.roundingUsed + "."));
        box.appendChild(basis);

        var totals = el("div", "totals");
        [["Pieces valued", String(v.countValued)], ["Net weight", grams(v.netWeightMg) + " g"],
         ["Stones, separately", "₹" + rupees(v.stoneTotalPaise)], ["Sold, excluded", String(v.soldExcluded)]].forEach(function (pair) {
          var c = el("div", "c");
          c.appendChild(el("div", "n", pair[1]));
          c.appendChild(el("div", "l", pair[0]));
          totals.appendChild(c);
        });
        var big = el("div", "c big");
        big.appendChild(el("div", "n", "₹" + rupees(v.totalPaise)));
        big.appendChild(el("div", "l", "Stock on this basis"));
        totals.appendChild(big);
        box.appendChild(totals);

        if (v.notValued && v.notValued.length) {
          var warn = el("div", "notvalued");
          warn.appendChild(el("h4", null, v.notValued.length + " piece(s) could not be valued and are NOT in the total"));
          var list = el("ul");
          v.notValued.forEach(function (note) { list.appendChild(el("li", null, note)); });
          warn.appendChild(list);
          box.appendChild(warn);
        }

        var table = el("table", "breakdown");
        var head = el("thead");
        var hr = el("tr");
        ["Tag", "Piece", "Purity", "Net g", "Rate used", "Value ₹", "HUID"].forEach(function (h, i) {
          hr.appendChild(el("th", i === 3 || i === 5 ? "num" : null, h));
        });
        head.appendChild(hr);
        table.appendChild(head);
        var body = el("tbody");
        v.pieces.forEach(function (p) {
          var tr = el("tr");
          tr.appendChild(el("td", null, p.tag));
          tr.appendChild(el("td", null, p.description || "—"));
          tr.appendChild(el("td", null, p.purityCode));
          tr.appendChild(el("td", "num", grams(p.netWeightMg)));
          tr.appendChild(el("td", null, p.rateUsedPaise ? "₹" + rupees(p.rateUsedPaise) + "/g fine, " + p.rateEffectiveOn : "— cost basis"));
          tr.appendChild(el("td", "num", rupees(p.valuePaise)));
          var huid = el("td");
          huid.appendChild(huidChip(p));
          tr.appendChild(huid);
          body.appendChild(tr);
        });
        table.appendChild(body);
        var wrap = el("div", "tablewrap");
        wrap.appendChild(table);
        box.appendChild(wrap);
      }).catch(fail);
  }

  /* ---------- HUID board ---------- */

  function loadHUIDs() {
    api("GET", "api/huids").then(function (board) {
      var box = byId("huid-board");
      clear(box);
      if (board.duplicates && board.duplicates.length) {
        var dup = el("div", "notvalued");
        dup.appendChild(el("h4", null, "A HUID is recorded against more than one piece"));
        var dl = el("ul");
        board.duplicates.forEach(function (d) { dl.appendChild(el("li", null, d)); });
        dup.appendChild(dl);
        box.appendChild(dup);
      }
      [["Recorded in this register", board.recorded, "rec"],
       ["No HUID recorded in this register", board.notRecorded, "none"],
       ["Recorded but not in HUID shape — check these", board.malformed, "bad"]].forEach(function (group) {
        box.appendChild(el("h3", "sub", group[0] + " (" + group[1].length + ")"));
        if (group[2] === "none") {
          box.appendChild(el("p", "hint", "This is not a finding that these pieces are unhallmarked, and not a finding about compliance either way. It means this register has no HUID for them."));
        }
        if (!group[1].length) { box.appendChild(el("p", "empty", "None.")); return; }
        var table = el("table", "breakdown");
        var body = el("tbody");
        group[1].forEach(function (p) {
          var tr = el("tr");
          tr.appendChild(el("td", null, p.tag));
          tr.appendChild(el("td", null, p.description || "—"));
          tr.appendChild(el("td", null, p.purityCode));
          tr.appendChild(el("td", "num", grams(p.netWeightMg) + " g"));
          var cell = el("td");
          cell.appendChild(el("span", "chip " + group[2], p.huid || "not recorded"));
          tr.appendChild(cell);
          body.appendChild(tr);
        });
        table.appendChild(body);
        var wrap = el("div", "tablewrap");
        wrap.appendChild(table);
        box.appendChild(wrap);
      });
    }).catch(fail);
  }

  /* ---------- documents ---------- */

  function renderDocuments() {
    var body = byId("doc-table").querySelector("tbody");
    clear(body);
    state.documents.forEach(function (d) {
      var tr = el("tr");
      tr.appendChild(el("td", null, d.number + (d.kind === "correction" ? " (correction)" : "")));
      tr.appendChild(el("td", null, d.issuedOn));
      tr.appendChild(el("td", null, d.customer.name || "—"));
      var status = el("td");
      status.appendChild(el("span", "chip " + (d.status === "draft" ? "bad" : "rec"), d.status));
      tr.appendChild(status);
      tr.appendChild(el("td", "num", rupees(d.totals.totalPaise)));
      tr.appendChild(el("td", null, d.supersededBy || (d.supersedes ? "supersedes " + d.supersedes : "—")));
      var actions = el("td");
      var view = el("button", "drop", "open");
      view.type = "button";
      view.addEventListener("click", function () { openDocument(d.number); });
      actions.appendChild(view);
      tr.appendChild(actions);
      body.appendChild(tr);
    });
    byId("doc-empty").hidden = state.documents.length > 0;
  }

  function openDocument(number) {
    api("GET", "api/document?number=" + encodeURIComponent(number)).then(function (doc) {
      var box = byId("doc-view");
      clear(box);
      box.appendChild(el("h3", "sub", doc.number));
      if (doc.supersededBy) {
        box.appendChild(el("p", "note", "This document has been superseded by " + doc.supersededBy + ". It stays on the register and it still prints; it is out of the day's takings."));
      }
      if (doc.status === "draft") {
        var draft = el("div", "draftbox");
        draft.appendChild(el("h3", null, "DRAFT — not a final tax invoice"));
        var list = el("ul");
        (doc.draftReasons || []).forEach(function (r) { list.appendChild(el("li", null, r)); });
        draft.appendChild(list);
        box.appendChild(draft);
      }
      var link = el("a", "btn ghost", "Download this bill as text");
      link.href = "api/document.txt?number=" + encodeURIComponent(doc.number);
      var row = el("div", "btnrow");
      row.appendChild(link);
      box.appendChild(row);
      box.appendChild(el("pre", "bill", doc.printed));
      box.scrollIntoView({ block: "start" });
    }).catch(fail);
  }

  function runDay() {
    if (!state) return;
    api("GET", "api/day?day=" + encodeURIComponent(byId("d-day").value || state.today)).then(function (day) {
      var box = byId("day-result");
      clear(box);
      var totals = el("div", "totals");
      [["Documents", String(day.documents)], ["Drafts", String(day.drafts)],
       ["Superseded", String(day.superseded)], ["No HUID recorded", String(day.piecesWithNoHuidRecorded)]].forEach(function (pair) {
        var c = el("div", "c");
        c.appendChild(el("div", "n", pair[1]));
        c.appendChild(el("div", "l", pair[0]));
        totals.appendChild(c);
      });
      var big = el("div", "c big");
      big.appendChild(el("div", "n", "₹" + rupees(day.totals.totalPaise)));
      big.appendChild(el("div", "l", "Taken on " + day.day));
      totals.appendChild(big);
      box.appendChild(totals);
      if (day.draftDocuments && day.draftDocuments.length) {
        box.appendChild(el("p", "note", "Drafts in this day's figures: " + day.draftDocuments.join(", ") + ". A draft is recorded but is not a final tax invoice."));
      }
      if (day.piecesWithMalformedHuid) {
        box.appendChild(el("p", "note", day.piecesWithMalformedHuid + " line(s) carry a HUID that is not six alphanumeric characters. Check them."));
      }
    }).catch(fail);
  }

  /* ---------- wiring ---------- */

  function wire() {
    var buttons = document.querySelectorAll(".tabs button");
    for (var i = 0; i < buttons.length; i++) {
      (function (button) {
        button.addEventListener("click", function () { showTab(button.getAttribute("data-tab")); });
      })(buttons[i]);
    }

    byId("bill-add-go").addEventListener("click", function () {
      var tag = byId("bill-add").value;
      if (!tag) { flash("Choose a piece first.", "bad"); return; }
      var p = piece(tag);
      billLines.push({
        tag: tag,
        makingBasis: (p && p.making && p.making.basis) || "none",
        makingAmount: p && p.making && p.making.basis === "per-gram" ? rupees(p.making.perGramPaise)
          : p && p.making && p.making.basis === "flat" ? rupees(p.making.flatPaise) : "",
        wastage: p && p.wastageBp ? percent(p.wastageBp) : "",
        hallmarking: ""
      });
      flash("");
      renderBillLines();
    });

    byId("bill-quote").addEventListener("click", function () { priceBill("api/quote", "Priced. Nothing has been recorded."); });
    byId("bill-issue").addEventListener("click", function () { priceBill("api/invoice", "Bill issued and recorded."); });

    byId("p-save").addEventListener("click", savePiece);
    byId("p-clear").addEventListener("click", clearPieceForm);

    byId("r-rate").addEventListener("input", renderRateCheck);
    byId("r-metal").addEventListener("change", renderRateCheck);
    byId("r-save").addEventListener("click", function () {
      var body;
      try {
        body = {
          metal: byId("r-metal").value,
          perGramFinePaise: toPaise(byId("r-rate").value),
          effectiveOn: byId("r-date").value,
          source: byId("r-source").value,
          recordedAt: ""
        };
      } catch (e) { fail(e); return; }
      api("POST", "api/rate", body).then(function () {
        flash("Rate recorded. Bills already issued are untouched.", "ok");
        load();
      }).catch(fail);
    });

    byId("v-basis").addEventListener("change", function () {
      api("PUT", "api/valuation-basis", { basis: byId("v-basis").value })
        .then(function (payload) { state = payload; render(); runValuation(); flash("Basis changed.", "ok"); })
        .catch(fail);
    });
    byId("v-run").addEventListener("click", runValuation);
    byId("d-run").addEventListener("click", runDay);

    byId("s-save").addEventListener("click", function () {
      api("PUT", "api/shop", {
        name: byId("s-name").value, place: byId("s-place").value, phone: byId("s-phone").value,
        gstin: byId("s-gstin").value, bisRegistration: byId("s-bis").value
      }).then(function (payload) { state = payload; render(); flash("Shop details saved.", "ok"); }).catch(fail);
    });

    byId("t-save").addEventListener("click", function () {
      var body;
      try {
        body = {
          metal: { label: "", basisPoints: toBp(byId("tax-metal").value), source: byId("taxsrc-metal").value, confirmed: byId("taxok-metal").checked },
          making: { label: "", basisPoints: toBp(byId("tax-making").value), source: byId("taxsrc-making").value, confirmed: byId("taxok-making").checked },
          hallmarking: { label: "", basisPoints: toBp(byId("tax-hallmarking").value), source: byId("taxsrc-hallmarking").value, confirmed: byId("taxok-hallmarking").checked }
        };
      } catch (e) { fail(e); return; }
      api("PUT", "api/taxes", body)
        .then(function (payload) { state = payload; render(); flash("GST rates saved.", "ok"); }).catch(fail);
    });

    byId("g-save").addEventListener("click", function () {
      api("PUT", "api/purity", {
        code: byId("g-code").value,
        label: byId("g-label").value,
        metal: byId("g-metal").value,
        finenessPerMille: parseInt(byId("g-fineness").value, 10) || 0,
        basis: byId("g-basis").value,
        confirmed: true
      }).then(function (payload) {
        state = payload;
        render();
        ["g-code", "g-label", "g-fineness", "g-basis"].forEach(function (id) { byId(id).value = ""; });
        flash("Purity grade saved and confirmed.", "ok");
      }).catch(fail);
    });
  }

  wire();
  load();
})();
