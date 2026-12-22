/* LUT Autopilot — the local interface.
 *
 * Every rule lives in the Go package behind /api. This file reads the answers
 * and draws them; it works nothing out itself, so there is no second copy of
 * the financial-year or alert logic to drift from the tested one.
 *
 * Everything is built with createElement and textContent, never innerHTML:
 * names and addresses are whatever the owner typed and go in as text. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }
  function val(id) { return byId(id).value.trim(); }

  // On a phone each row is stacked, so every cell carries its column's name.
  function labelCells(table) {
    var names = Array.prototype.map.call(table.tHead.rows[0].cells, function (th) { return th.textContent; });
    Array.prototype.forEach.call(table.tBodies[0].rows, function (tr) {
      Array.prototype.forEach.call(tr.cells, function (cell, i) { cell.setAttribute("data-label", names[i]); });
    });
  }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  function fail(err) { flash(err.message, "bad"); }

  var state = { entities: [], settings: {}, today: "", currentFy: "" };

  /* ---------- tabs ---------- */

  function showTab(name) {
    document.querySelectorAll("[data-tab]").forEach(function (b) {
      b.setAttribute("aria-pressed", b.getAttribute("data-tab") === name ? "true" : "false");
    });
    document.querySelectorAll(".panel").forEach(function (p) { p.hidden = p.id !== "panel-" + name; });
    flash("");
  }
  document.querySelectorAll("[data-tab]").forEach(function (b) {
    b.addEventListener("click", function () { showTab(b.getAttribute("data-tab")); });
  });

  /* ---------- financial years ---------- */

  function fyLabel(start) { return start + "-" + String((start + 1) % 100).padStart(2, "0"); }
  function fyStart(label) { return parseInt(String(label).slice(0, 4), 10); }

  function fillFYs(select, around, preferred) {
    var keep = select.value;
    clear(select);
    for (var y = around + 1; y >= around - 3; y--) {
      var o = el("option", "", fyLabel(y));
      o.value = fyLabel(y);
      select.appendChild(o);
    }
    select.value = keep || preferred;
  }

  function fillEntities(select) {
    var keep = select.value;
    clear(select);
    state.entities.forEach(function (e) {
      var o = el("option", "", (e.tradeName || e.legalName) + " · " + e.gstin);
      o.value = e.gstin;
      select.appendChild(o);
    });
    if (keep && state.entities.some(function (e) { return e.gstin === keep; })) select.value = keep;
  }

  /* ---------- load ---------- */

  function load() {
    return api("GET", "api/state").then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile;
      byId("data-file-2").textContent = s.dataFile;
      if (!byId("asof").value) byId("asof").value = s.today;
      byId("s-days").value = s.settings.alertDays;
      byId("s-rate").value = s.settings.defaultRate;
      if (!byId("i-rate").value) byId("i-rate").value = s.settings.defaultRate;
      var cur = fyStart(s.currentFy);
      fillFYs(byId("f-fy"), cur, fyLabel(cur));
      fillFYs(byId("p-fy"), cur, fyLabel(cur + 1));
      ["f-entity", "p-entity", "i-entity"].forEach(function (id) { fillEntities(byId(id)); });
      renderEntities();
      return loadBoard();
    }).catch(fail);
  }

  /* ---------- status ---------- */

  function loadBoard() {
    var asOf = byId("asof").value;
    return api("GET", "api/board" + (asOf ? "?asOf=" + encodeURIComponent(asOf) : "")).then(renderBoard).catch(fail);
  }
  byId("asof").addEventListener("change", loadBoard);

  function renderBoard(board) {
    var counts = byId("counts");
    clear(counts);
    [["red", "Act now"], ["amber", "Renewal due"], ["green", "Covered"], ["grey", "Not exporting"]].forEach(function (pair) {
      var c = el("div", "c " + pair[0]);
      c.appendChild(el("div", "n", board.counts[pair[0]]));
      c.appendChild(el("div", "l", pair[1]));
      counts.appendChild(c);
    });

    var body = byId("board").querySelector("tbody");
    clear(body);
    board.rows.forEach(function (s) {
      var tr = el("tr");
      var chipCell = el("td");
      chipCell.appendChild(el("span", "chip " + s.level, s.state.replace("-", " ")));
      tr.appendChild(chipCell);

      var who = el("td");
      who.appendChild(el("span", "", s.name));
      who.appendChild(el("span", "sub2 mono", s.gstin));
      tr.appendChild(who);

      var inForce = el("td");
      if (s.arn) {
        inForce.appendChild(el("span", "", s.fy + " · " + s.arn));
        inForce.appendChild(el("span", "sub2", "filed " + s.filedOn + ", to " + s.validUntil));
      } else {
        inForce.appendChild(el("span", "", "none for " + s.fy));
      }
      tr.appendChild(inForce);

      tr.appendChild(el("td", "num", s.state === "dormant" ? "" : s.daysLeft));

      var what = el("td");
      what.appendChild(el("span", "", s.headline));
      what.appendChild(el("span", "sub2", s.advice));
      tr.appendChild(what);

      var acts = el("td", "acts");
      if (s.state !== "dormant" && s.state !== "ineligible") {
        var b = el("button", "", "Pack");
        b.type = "button";
        b.addEventListener("click", function () {
          byId("p-entity").value = s.gstin;
          byId("p-fy").value = (s.state === "lapsed" || s.state === "missing") ? s.fy : s.nextFy;
          showTab("pack");
          buildPack();
        });
        acts.appendChild(b);
      }
      tr.appendChild(acts);
      body.appendChild(tr);
    });
    labelCells(byId("board"));
    byId("board-empty").hidden = board.rows.length > 0;
    byId("board").hidden = board.rows.length === 0;

    var bar = byId("alertbar");
    clear(bar);
    var urgent = board.rows.filter(function (s) { return s.level === "red" || s.level === "amber"; });
    bar.hidden = urgent.length === 0;
    if (urgent.length) {
      bar.className = "alertbar" + (urgent.some(function (s) { return s.level === "red"; }) ? " red" : "");
      bar.appendChild(el("strong", "", urgent.length === 1 ? "One registration needs its LUT seen to" : urgent.length + " registrations need their LUT seen to"));
      var ul = el("ul");
      urgent.forEach(function (s) { ul.appendChild(el("li", "", s.name + " (" + s.gstin + "): " + s.headline)); });
      bar.appendChild(ul);
    }
  }

  /* ---------- entities ---------- */

  var witnessIds = [["w1-name", "w1-address", "w1-occ"], ["w2-name", "w2-address", "w2-occ"]];

  function fillForm(e) {
    byId("e-gstin").value = e ? e.gstin : "";
    byId("e-legal").value = e ? e.legalName : "";
    byId("e-trade").value = e ? e.tradeName : "";
    byId("e-place").value = e ? e.place : "";
    byId("e-address").value = e ? e.address : "";
    byId("e-sig-name").value = e ? e.signatory.name : "";
    byId("e-sig-desig").value = e ? e.signatory.designation : "";
    witnessIds.forEach(function (ids, i) {
      var w = e ? e.witnesses[i] : { name: "", address: "", occupation: "" };
      byId(ids[0]).value = w.name; byId(ids[1]).value = w.address; byId(ids[2]).value = w.occupation;
    });
    byId("e-dormant").checked = !!(e && e.dormant);
    byId("e-prosecuted").checked = !!(e && e.prosecuted);
    byId("entity-form-title").textContent = e ? "Edit " + (e.tradeName || e.legalName) : "Add an entity";
  }
  byId("entity-reset").addEventListener("click", function () { fillForm(null); });

  byId("entity-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var entity = {
      gstin: val("e-gstin"), legalName: val("e-legal"), tradeName: val("e-trade"),
      address: val("e-address"), place: val("e-place"),
      signatory: { name: val("e-sig-name"), designation: val("e-sig-desig") },
      witnesses: witnessIds.map(function (ids) { return { name: val(ids[0]), address: val(ids[1]), occupation: val(ids[2]) }; }),
      dormant: byId("e-dormant").checked, prosecuted: byId("e-prosecuted").checked
    };
    api("PUT", "api/entity", entity).then(function (saved) {
      fillForm(null);
      return load().then(function () { flash("Saved " + saved.legalName + " (" + saved.gstin + ").", "ok"); });
    }).catch(fail);
  });

  function renderEntities() {
    var list = byId("entity-list");
    clear(list);
    if (!state.entities.length) {
      list.appendChild(el("p", "empty", "No entities yet."));
      return;
    }
    state.entities.forEach(function (e) {
      var card = el("div", "entity");
      var head = el("div", "head");
      head.appendChild(el("span", "name", e.tradeName || e.legalName));
      head.appendChild(el("span", "mono", e.gstin));
      if (e.dormant) head.appendChild(el("span", "chip", "not exporting"));
      if (e.prosecuted) head.appendChild(el("span", "chip red", "bond needed"));
      head.appendChild(el("span", "sp"));
      var edit = el("button", "", "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { fillForm(e); byId("e-gstin").focus(); });
      var del = el("button", "danger", "Delete");
      del.type = "button";
      del.addEventListener("click", function () {
        if (!window.confirm("Delete " + e.legalName + " and its LUT history?")) return;
        api("DELETE", "api/entity?gstin=" + encodeURIComponent(e.gstin)).then(load).catch(fail);
      });
      head.appendChild(edit); head.appendChild(del);
      card.appendChild(head);

      if (!e.filings.length) {
        card.appendChild(el("p", "empty", "No LUT recorded yet."));
      } else {
        var t = el("table", "breakdown");
        var hr = el("tr");
        ["Year", "ARN", "Filed on", "Note", ""].forEach(function (h) { hr.appendChild(el("th", "", h)); });
        var thead = el("thead"); thead.appendChild(hr); t.appendChild(thead);
        var tb = el("tbody");
        e.filings.forEach(function (f) {
          var tr = el("tr");
          tr.appendChild(el("td", "", f.fy));
          tr.appendChild(el("td", "mono", f.arn));
          tr.appendChild(el("td", "", f.filedOn));
          tr.appendChild(el("td", "", f.note));
          var td = el("td");
          var rm = el("button", "danger", "Remove");
          rm.type = "button";
          rm.addEventListener("click", function () {
            if (!window.confirm("Remove the " + f.fy + " LUT record?")) return;
            api("DELETE", "api/filing?gstin=" + encodeURIComponent(e.gstin) + "&fy=" + encodeURIComponent(f.fy)).then(load).catch(fail);
          });
          td.appendChild(rm); tr.appendChild(td);
          tb.appendChild(tr);
        });
        t.appendChild(tb);
        labelCells(t);
        card.appendChild(t);
      }
      list.appendChild(card);
    });
  }

  byId("filing-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    if (!val("f-entity")) { flash("Add an entity first.", "bad"); return; }
    api("PUT", "api/filing", {
      gstin: val("f-entity"),
      filing: { fy: val("f-fy"), arn: val("f-arn"), filedOn: val("f-date"), note: val("f-note") }
    }).then(function () {
      byId("f-arn").value = ""; byId("f-note").value = "";
      return load().then(function () { flash("LUT recorded.", "ok"); });
    }).catch(fail);
  });

  /* ---------- pack ---------- */

  var lastPackText = "";

  function packQuery() {
    return "?gstin=" + encodeURIComponent(val("p-entity")) + "&fy=" + encodeURIComponent(val("p-fy"));
  }

  function buildPack() {
    if (!val("p-entity")) { flash("Add an entity first.", "bad"); return; }
    api("GET", "api/pack" + packQuery()).then(function (p) {
      var out = byId("p-result");
      clear(out);
      out.appendChild(el("p", "ready-banner " + (p.ready ? "yes" : "no"),
        p.ready ? "Ready to file for " + p.fy + "." : "Not ready: fix the blocking items first."));
      if (p.issues.length) {
        var ul = el("ul", "issues");
        p.issues.forEach(function (i) {
          var li = el("li", i.blocking ? "block" : "");
          li.appendChild(el("span", "t", i.blocking ? "BLOCKING" : "NOTE"));
          li.appendChild(document.createTextNode(i.message));
          ul.appendChild(li);
        });
        out.appendChild(ul);
      }
      var pre = el("pre", "pack", p.text);
      pre.tabIndex = 0;
      out.appendChild(pre);
      lastPackText = p.text;
      byId("p-copy").disabled = false;
      var dl = byId("p-download");
      dl.href = "api/pack.txt" + packQuery();
      dl.hidden = false;
    }).catch(fail);
  }
  byId("p-build").addEventListener("click", buildPack);
  byId("p-copy").addEventListener("click", function () {
    if (!navigator.clipboard) { flash("This browser will not copy for us; select the text and copy it.", "bad"); return; }
    navigator.clipboard.writeText(lastPackText).then(function () { flash("Pack copied.", "ok"); }, function () {
      flash("Could not copy; select the text and copy it.", "bad");
    });
  });

  /* ---------- invoices ---------- */

  byId("i-check").addEventListener("click", function () {
    if (!val("i-entity")) { flash("Add an entity first.", "bad"); return; }
    api("POST", "api/exposure", { gstin: val("i-entity"), defaultRate: val("i-rate"), invoices: byId("i-text").value })
      .then(renderExposure).catch(fail);
  });

  function rupees(paise) {
    var neg = paise < 0; paise = Math.abs(paise);
    var whole = String(Math.floor(paise / 100)), frac = String(paise % 100).padStart(2, "0");
    if (whole.length > 3) {
      var head = whole.slice(0, -3), tail = whole.slice(-3);
      head = head.replace(/\B(?=(\d{2})+(?!\d))/g, ",");
      whole = head + "," + tail;
    }
    return (neg ? "-" : "") + "₹" + whole + "." + frac;
  }

  function renderExposure(x) {
    var out = byId("i-result");
    clear(out);
    var top = el("div", "result-primary");
    top.appendChild(el("div", "k", "IGST on invoices with no LUT cover"));
    top.appendChild(el("div", "v", x.rows.length ? x.text.uncoveredIgst : "Nothing checked"));
    top.appendChild(el("div", "sub", x.uncoveredCount + " uncovered (taxable " + x.text.uncoveredValue + "), " +
      x.coveredCount + " covered (taxable " + x.text.coveredValue + ")" +
      (x.warnings.length ? ". " + x.warnings.length + " line(s) skipped and not counted here." : "")));
    out.appendChild(top);
    if (x.warnings.length) {
      var ul = el("ul", "issues");
      x.warnings.forEach(function (w) { var li = el("li", "block"); li.appendChild(el("span", "t", "SKIPPED")); li.appendChild(document.createTextNode(w)); ul.appendChild(li); });
      out.appendChild(ul);
    }
    if (!x.rows.length) return;
    var wrap = el("div", "tablewrap");
    wrap.tabIndex = 0;
    var t = el("table", "breakdown board");
    var hr = el("tr");
    [["Invoice", ""], ["Date", ""], ["Taxable", "num"], ["Rate", "num"], ["IGST exposed", "num"], ["Why", ""]].forEach(function (h) { hr.appendChild(el("th", h[1], h[0])); });
    var thead = el("thead"); thead.appendChild(hr); t.appendChild(thead);
    var tb = el("tbody");
    x.rows.forEach(function (r) {
      var tr = el("tr", r.covered ? "" : "gone");
      tr.appendChild(el("td", "mono", r.number));
      tr.appendChild(el("td", "", r.date));
      tr.appendChild(el("td", "num", rupees(r.value)));
      tr.appendChild(el("td", "num", (r.rateBp / 100) + "%"));
      tr.appendChild(el("td", "num", r.covered ? "-" : rupees(r.exposed)));
      tr.appendChild(el("td", "", r.reason));
      tb.appendChild(tr);
    });
    t.appendChild(tb);
    labelCells(t);
    wrap.appendChild(t);
    out.appendChild(wrap);
  }

  /* ---------- settings ---------- */

  byId("settings-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("PUT", "api/settings", { alertDays: parseInt(val("s-days"), 10) || 0, defaultRate: val("s-rate") })
      .then(function () { return load().then(function () { flash("Settings saved.", "ok"); }); }).catch(fail);
  });

  load();
})();
