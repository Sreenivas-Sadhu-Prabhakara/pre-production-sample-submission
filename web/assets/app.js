/* Pre-production sample submission and approval tracker — the local interface.
 *
 * Every rule lives in the Go package behind /api. This file reads the answers
 * and draws them; it works nothing out for itself, so there is no second copy
 * of the version derivation, the red-seal gate or the ageing split to drift out
 * of step with the one that is tested.
 *
 * Everything is built with createElement and textContent rather than innerHTML:
 * a buyer comment or a style note is whatever somebody typed, and it goes into
 * the page as text and never as markup. */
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
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }

  /* Every option carries an explicit value. An <option> with no value submits
     its own label text, which is how a placeholder ends up in a register. */
  function option(select, value, label) {
    var node = document.createElement("option");
    node.value = value;
    node.textContent = label;
    select.appendChild(node);
    return node;
  }

  function fillVocab(select, entries, placeholder) {
    clear(select);
    if (placeholder) option(select, "", placeholder);
    entries.forEach(function (entry) { option(select, entry.value, entry.label); });
  }

  function query(params) {
    var parts = [];
    Object.keys(params).forEach(function (key) {
      var value = params[key];
      if (value === undefined || value === null || value === "") return;
      parts.push(encodeURIComponent(key) + "=" + encodeURIComponent(value));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }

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

  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  /* ---------- state the page keeps ---------- */

  var state = null;     // the last /api/state payload
  var board = null;     // the last /api/board payload
  var trail = null;     // the last /api/trail payload
  var orderId = "";

  function asOf() { return byId("asof").value || ""; }

  /* ---------- chips ---------- */

  var CHIP = {
    "approved": "green",
    "waived": "green",
    "not-required": "grey",
    "not-logged": "red",
    "rejected": "red",
    "approved-against-an-earlier-style": "red",
    "awaiting-revision": "amber",
    "not-submitted": "amber",
    "awaiting-buyer": "amber",
    "in-transit": "grey"
  };

  function chip(status, label) {
    return el("span", "chip " + (CHIP[status] || "grey"), label);
  }

  /* ---------- the bulk gate ---------- */

  function renderBulk() {
    var host = byId("bulk-answer");
    clear(host);
    if (!board) {
      host.appendChild(el("p", "empty", "Open an order, or choose one above, to see whether bulk is released."));
      return;
    }
    var bulk = board.bulk;
    var box = el("div", "gate " + (bulk.released ? "yes" : "no"));
    box.appendChild(el("p", "verdict", bulk.released ? "BULK IS RELEASED" : "BULK IS NOT RELEASED"));
    box.appendChild(el("p", "basis", bulk.basis));

    if (bulk.sealEvent) {
      var seal = el("p", "seal", "Seal on record: " + bulk.sealTypeLabel + " v" + bulk.sealVersion +
        ", sealed " + (bulk.sealedOn || "no date") +
        (bulk.sealReference ? ", ref " + bulk.sealReference : "") +
        ", entry " + bulk.sealEvent +
        (bulk.sealStyleRev ? ", style revision " + bulk.sealStyleRev : ""));
      box.appendChild(seal);
    }

    if (bulk.blocking && bulk.blocking.length) {
      box.appendChild(el("h4", null, "Why bulk is not released"));
      var why = el("ul");
      bulk.blocking.forEach(function (line) { why.appendChild(el("li", null, line)); });
      box.appendChild(why);
    }
    if (bulk.outstanding && bulk.outstanding.length) {
      box.appendChild(el("h4", null, "Sample work still open on this order"));
      var open = el("ul");
      bulk.outstanding.forEach(function (line) { open.appendChild(el("li", null, line)); });
      box.appendChild(open);
    }
    host.appendChild(box);

    if (board.chain && !board.chain.intact) host.appendChild(chainBox(board.chain));
    if (board.shipKnown) {
      host.appendChild(el("p", "note", "Ship date " + board.shipOn + " — " +
        (board.daysToShip >= 0 ? board.daysToShip + " day(s) away" : Math.abs(board.daysToShip) + " day(s) ago") +
        ". Style " + board.style + " at revision " + board.styleRev + "."));
    }
  }

  /* ---------- the sample board ---------- */

  function countCell(n, label, tone) {
    var cell = el("div", "c" + (tone ? " " + tone : ""));
    cell.appendChild(el("div", "n", n));
    cell.appendChild(el("div", "l", label));
    return cell;
  }

  function chainBox(chain) {
    var box = el("div", "chainbox" + (chain.intact ? "" : " broken"));
    if (chain.intact) {
      box.appendChild(el("span", null, "Register verifies: " + chain.events +
        " entries, hash chain intact (" + chain.tag + ")."));
      return box;
    }
    box.appendChild(el("span", null, "THIS REGISTER DOES NOT VERIFY. Entry " +
      chain.break.eventId + " (number " + chain.break.seq + "): " + chain.break.reason +
      ". The data file has been changed outside this tool, by hand or by another program. " +
      "Treat every entry from here on as unproven and go back to the buyer's own mail for the evidence."));
    return box;
  }

  function ageingBlock(ageing) {
    var box = el("div", "age");
    if (!ageing || !ageing.dated) {
      box.appendChild(el("p", "nodate", (ageing && ageing.reason) ||
        "No dated entry, so there is no ageing. This is not nought days."));
      return box;
    }
    var ours = 0, transit = 0, theirs = 0;
    (ageing.byParty || []).forEach(function (row) {
      if (row.party === "maker") ours += row.days;
      else if (row.party === "transit") transit += row.days;
      else theirs += row.days;
    });
    var total = ours + transit + theirs;
    if (total > 0) {
      var bar = el("div", "bar");
      [["ours", ours], ["transit", transit], ["theirs", theirs]].forEach(function (pair) {
        if (pair[1] <= 0) return;
        var seg = el("span", pair[0]);
        seg.style.width = (pair[1] * 100 / total).toFixed(2) + "%";
        bar.appendChild(seg);
      });
      box.appendChild(bar);
    }
    var key = el("p", "key");
    key.appendChild(el("b", null, ageing.totalDays + " day(s) elapsed"));
    key.appendChild(el("span", null, " · sampling room " + ours + " · courier " + transit + " · buyer side " + theirs));
    if (!ageing.closed) {
      key.appendChild(el("span", null, " · with the " + ageing.withLabel + " since " +
        (ageing.withSince || "?") + " (" + ageing.daysInCourt + " day(s))"));
    } else {
      key.appendChild(el("span", null, " · closed " + (ageing.closedOn || "")));
    }
    box.appendChild(key);
    if (ageing.reason) box.appendChild(el("p", "nodate", ageing.reason));
    return box;
  }

  function renderBoard() {
    var counts = byId("board-counts");
    var chainHost = byId("board-chain");
    var blockers = byId("board-blockers");
    var types = byId("board-types");
    [counts, chainHost, blockers, types].forEach(clear);
    if (!board) {
      types.appendChild(el("p", "empty", "Choose an order above."));
      return;
    }

    var c = board.counts;
    counts.appendChild(countCell(c.blocking, "blocking", c.blocking ? "red" : "green"));
    counts.appendChild(countCell(c.notLogged, "nothing logged", c.notLogged ? "red" : null));
    counts.appendChild(countCell(c.approved, "approved", "green"));
    counts.appendChild(countCell(c.withBuyer, "with the buyer", c.withBuyer ? "amber" : null));
    counts.appendChild(countCell(c.withUs, "with us", c.withUs ? "amber" : null));
    counts.appendChild(countCell(c.daysWithUs, "days ours"));
    counts.appendChild(countCell(c.daysWithThem, "days theirs"));
    if (c.undated) counts.appendChild(countCell(c.undated, "undated", "red"));

    chainHost.appendChild(chainBox(board.chain));

    if (!board.blockers.length) {
      blockers.appendChild(el("p", "empty", "Nothing on the sample plan is blocking. That is not the same as bulk being released — see “May we cut?”."));
    }
    board.blockers.forEach(function (b) {
      var row = el("div", "srow blocking");
      var head = el("div", "head");
      head.appendChild(el("span", "name", b.label));
      head.appendChild(chip(b.status, b.status.replace(/-/g, " ")));
      if (!b.dated) {
        head.appendChild(el("span", "sub", "no clock"));
      } else if (b.party === "closed") {
        head.appendChild(el("span", "sub", b.holding + " · " + b.totalDays + " day(s) elapsed"));
      } else {
        head.appendChild(el("span", "sub", b.holding + " · " + b.days +
          " day(s) · " + b.totalDays + " elapsed"));
      }
      row.appendChild(head);
      row.appendChild(el("p", "statement", b.statement));
      /* The reason is already inside the statement for a never-logged sample. */
      if (b.reason && b.status !== "not-logged") row.appendChild(el("p", "statement", b.reason));
      blockers.appendChild(row);
    });

    board.types.forEach(function (view) {
      var row = el("div", "srow " + (view.blocking ? "blocking" : "clear"));
      var head = el("div", "head");
      head.appendChild(el("span", "name", view.label));
      head.appendChild(chip(view.status, view.statusLabel));
      if (!view.required) head.appendChild(el("span", "chip grey", "not on the plan"));
      if (view.seal && view.seal !== "none") head.appendChild(el("span", "chip green", view.seal + " seal"));
      head.appendChild(el("span", "what", view.note));
      row.appendChild(head);
      row.appendChild(el("p", "statement", view.statement));

      if (view.versions.length) {
        var list = el("div", "vers");
        view.versions.forEach(function (v) {
          var line = el("div", "ver" + (v.styleStale ? " strand" : ""));
          line.appendChild(el("b", null, "v" + v.version));
          line.appendChild(el("span", null, v.stateLabel));
          if (v.submittedOn) line.appendChild(el("span", null, "sent " + v.submittedOn));
          (v.submissions || []).forEach(function (sub) {
            line.appendChild(el("span", null, "[" + (sub.courier || "?") + " " + (sub.awb || "no AWB") +
              (sub.receivedOn ? " · received " + sub.receivedOn : " · receipt not confirmed") + "]"));
          });
          if (v.comments && v.comments.length) line.appendChild(el("span", null, v.comments.length + " comment(s)"));
          if (v.seal && v.seal !== "none") line.appendChild(el("span", null, v.seal + " seal"));
          line.appendChild(el("span", null, "style rev " + v.styleRev));
          if (v.superseded) line.appendChild(el("span", null, "superseded by v" + v.supersededBy));
          list.appendChild(line);
        });
        row.appendChild(list);
      }
      if (view.latest) row.appendChild(ageingBlock(view.ageing));
      types.appendChild(row);
    });
  }

  /* ---------- the trail ---------- */

  function renderTrail() {
    var chainHost = byId("trail-chain");
    var rows = byId("trail-rows");
    clear(chainHost); clear(rows);
    if (!trail) { rows.appendChild(el("p", "empty", "Choose an order above.")); return; }
    chainHost.appendChild(chainBox(trail.chain));
    if (!trail.rows.length) {
      rows.appendChild(el("p", "empty", "Nothing has been recorded on this order yet."));
      return;
    }
    var list = el("div", "trail");
    trail.rows.forEach(function (row) {
      var item = el("div", "t" + (row.superseded ? " dead" : ""));
      var meta = el("div", "meta");
      meta.appendChild(el("span", null, row.id));
      meta.appendChild(el("span", null, row.kindLabel));
      meta.appendChild(el("span", null, "happened " + (row.on || "no date")));
      meta.appendChild(el("span", null, "recorded " + String(row.recordedAt).replace("T", " ").replace("Z", " UTC")));
      if (row.author) meta.appendChild(el("span", null, "by " + row.author));
      item.appendChild(meta);
      item.appendChild(el("div", "body", row.line));
      if (row.superseded) {
        item.appendChild(el("div", "corr", "Corrected by entry " + row.supersededBy +
          ". This entry stays on the register: that it was corrected, and when, is part of the evidence."));
      }
      if (row.supersedes) item.appendChild(el("div", "corr", "This entry corrects " + row.supersedes + "."));
      list.appendChild(item);
    });
    rows.appendChild(list);
  }

  /* ---------- all orders ---------- */

  function renderOrders() {
    var host = byId("orders-rows");
    clear(host);
    if (!state || !state.orders.length) {
      host.appendChild(el("p", "empty", "No orders yet. Open one under Orders & settings."));
      return;
    }
    var list = el("div", "olist");
    state.orders.forEach(function (row) {
      var item = el("button", "orow " + (row.released ? "yes" : "no") + (row.order === orderId ? " active" : ""));
      item.type = "button";
      var top = el("div", "top");
      top.appendChild(el("span", "who", row.buyer));
      top.appendChild(el("span", "sub", (row.po ? row.po + " · " : "") + row.style + " rev " + row.styleRev));
      if (row.shipKnown) top.appendChild(el("span", "sub", "ships " + row.shipOn + " (" + row.daysToShip + " d)"));
      top.appendChild(el("span", "chip " + (row.released ? "green" : "red"), row.released ? "bulk released" : "bulk held"));
      if (!row.chainIntact) top.appendChild(el("span", "chip red", "register does not verify"));
      if (row.blockers) top.appendChild(el("span", "chip amber", row.blockers + " blocking"));
      item.appendChild(top);
      item.appendChild(el("div", "line", row.bulkLine));
      if (row.topBlocker) item.appendChild(el("div", "line", row.topBlocker));
      item.addEventListener("click", function () {
        byId("order").value = row.order;
        orderId = row.order;
        refresh();
        showTab("board");
      });
      list.appendChild(item);
    });
    host.appendChild(list);
  }

  /* ---------- setup ---------- */

  function renderPlan(checked) {
    var host = byId("o-required");
    clear(host);
    var opts = el("div", "opts");
    state.types.forEach(function (entry) {
      var label = el("label");
      var box = document.createElement("input");
      box.type = "checkbox";
      box.value = entry.value;
      box.checked = checked.indexOf(entry.value) >= 0;
      box.setAttribute("data-plan", "1");
      label.appendChild(box);
      label.appendChild(el("span", null, entry.label));
      opts.appendChild(label);
    });
    host.appendChild(opts);
  }

  function planSelection() {
    var out = [];
    Array.prototype.forEach.call(document.querySelectorAll("[data-plan]"), function (box) {
      if (box.checked) out.push(box.value);
    });
    return out;
  }

  function renderSetup() {
    byId("setup-data").textContent = "Everything you type is in " + state.dataFile +
      ", on this machine, readable by your account alone. This tool makes no outbound connection of any " +
      "kind: no mail is sent, no buyer portal is contacted, nothing is uploaded. Back the file up the way " +
      "you back up anything else that matters.";
    byId("s-author").value = state.author || "";
    var host = byId("order-edit");
    clear(host);
    if (!board) { host.appendChild(el("p", "empty", "Choose an order above.")); return; }
    var lines = [
      "Buyer: " + board.buyer + (board.buyingHouse ? " (via " + board.buyingHouse + ")" : ""),
      "PO: " + (board.po || "—") + " · Style: " + board.style + " at revision " + board.styleRev +
        (board.styleName ? " — " + board.styleName : ""),
      "Quantity: " + (board.pieces || "—") + " pieces · Ship: " + (board.shipOn || "—") + " · Season: " + (board.season || "—")
    ];
    lines.forEach(function (line) { host.appendChild(el("p", "statement", line)); });
    host.appendChild(el("p", "hint", "To change the style reference, log a style-revision entry: it steps the revision " +
      "and strands every approval taken against the earlier garment, which is exactly what a style change does."));
  }

  /* ---------- the entry form ---------- */

  var VERSIONED = ["logged", "dispatched", "received", "handover", "comment", "decision"];

  function shapeEntryForm() {
    var kind = byId("e-kind").value;
    var versioned = VERSIONED.indexOf(kind) >= 0;
    byId("f-type").hidden = !(versioned || kind === "waived");
    byId("f-version").hidden = !versioned;
    byId("f-courier").hidden = kind !== "dispatched";
    byId("f-party").hidden = !(kind === "received" || kind === "handover");
    byId("f-decision").hidden = kind !== "decision";

    var hints = {
      "logged": "Books a new version into the register. The next version number is used unless you give one; versions are consecutive so an approval can always be read back against the right sample.",
      "dispatched": "The courier and the AWB are the proof the sample left. A version can be dispatched more than once — a lost parcel remade — and both AWBs stay on the same version.",
      "received": "When the other side confirms receipt, their clock starts. Until then the days sit with the courier.",
      "handover": "Custody moved without a courier: the buying house passed it on, or a visiting QA took it at the factory. Ageing pauses on one side and resumes on the other.",
      "comment": "The comment is the evidence in a claim, so it needs its reference or its substance. It puts the ball back in the sampling room's court.",
      "decision": "A decision binds to THIS version and to no other. A red seal needs the reference it came on, because it is the entry that releases bulk cutting.",
      "waived": "A stage dropped by buyer agreement. It needs the reason: a sample dropped without one is indistinguishable on a board from one nobody did.",
      "style-revised": "The garment changed. The revision steps, and every approval taken against the earlier revision stops covering the order.",
      "note": "Something worth having on the record that changes no status."
    };
    byId("entry-hint").textContent = hints[kind] || "";
  }

  function fillSupersedes() {
    var select = byId("e-supersedes");
    clear(select);
    option(select, "", "— not a correction —");
    if (!trail) return;
    var replaced = {};
    trail.rows.forEach(function (row) { if (row.supersedes) replaced[row.supersedes] = true; });
    trail.rows.forEach(function (row) {
      if (replaced[row.id]) return;
      option(select, row.id, row.id + " · " + (row.on || "no date") + " · " + row.line.slice(0, 70));
    });
  }

  function submitEntry(event) {
    event.preventDefault();
    if (!orderId) { flash("Choose an order first.", "bad"); return; }
    var body = {
      kind: byId("e-kind").value,
      on: byId("e-on").value || "",
      type: byId("f-type").hidden ? "" : byId("e-type").value,
      version: byId("f-version").hidden ? 0 : (parseInt(byId("e-version").value, 10) || 0),
      party: byId("f-party").hidden ? "" : byId("e-party").value,
      courier: byId("f-courier").hidden ? "" : byId("e-courier").value,
      awb: byId("f-courier").hidden ? "" : byId("e-awb").value,
      verdict: byId("f-decision").hidden ? "" : byId("e-verdict").value,
      seal: byId("f-decision").hidden ? "" : byId("e-seal").value,
      reference: byId("e-reference").value,
      author: byId("e-author").value,
      note: byId("e-note").value,
      supersedes: byId("e-supersedes").value
    };
    api("POST", "/api/entry" + query({ order: orderId, asOf: asOf() }), body).then(function (result) {
      flash("Entry " + result.entry.id + " appended: " + result.entry.kind + ". It cannot be edited or removed; " +
        "a mistake is corrected by a new entry that names it.", "ok");
      byId("e-reference").value = "";
      byId("e-note").value = "";
      byId("e-version").value = "";
      byId("e-awb").value = "";
      byId("e-supersedes").value = "";
      return refresh();
    }).catch(fail);
  }

  function submitOrder(event) {
    event.preventDefault();
    var body = {
      buyer: byId("o-buyer").value,
      buyingHouse: byId("o-house").value,
      po: byId("o-po").value,
      style: byId("o-style").value,
      styleName: byId("o-stylename").value,
      season: byId("o-season").value,
      pieces: parseInt(byId("o-pieces").value, 10) || 0,
      shipOn: byId("o-ship").value || "",
      required: planSelection()
    };
    api("POST", "/api/order", body).then(function (created) {
      flash("Order " + created.id + " opened.", "ok");
      byId("order-form").reset();
      orderId = created.id;
      return load().then(function () { showTab("entry"); });
    }).catch(fail);
  }

  /* ---------- tabs ---------- */

  function showTab(name) {
    Array.prototype.forEach.call(document.querySelectorAll("[data-tab]"), function (button) {
      var on = button.getAttribute("data-tab") === name;
      button.setAttribute("aria-pressed", on ? "true" : "false");
      byId("panel-" + button.getAttribute("data-tab")).hidden = !on;
    });
  }

  /* ---------- loading ---------- */

  function refresh() {
    if (!orderId) {
      board = null; trail = null;
      renderBulk(); renderBoard(); renderTrail(); renderOrders();
      return Promise.resolve();
    }
    return Promise.all([
      api("GET", "/api/board" + query({ order: orderId, asOf: asOf() })),
      api("GET", "/api/trail" + query({ order: orderId }))
    ]).then(function (both) {
      board = both[0];
      trail = both[1];
      renderBulk(); renderBoard(); renderTrail(); renderOrders(); renderSetup(); fillSupersedes();
    }).catch(fail);
  }

  function load() {
    return api("GET", "/api/state" + query({ asOf: asOf() })).then(function (payload) {
      state = payload;
      byId("data-file").textContent = payload.dataFile.split("/").pop();
      if (!byId("asof").value) byId("asof").value = payload.today;
      if (!byId("e-on").value) byId("e-on").value = payload.today;
      if (!byId("e-author").value) byId("e-author").value = payload.author || "";

      fillVocab(byId("e-kind"), payload.kinds);
      fillVocab(byId("e-type"), payload.types);
      fillVocab(byId("e-party"), payload.parties.filter(function (p) {
        return p.value !== "transit" && p.value !== "closed";
      }));
      fillVocab(byId("e-verdict"), payload.verdicts);
      fillVocab(byId("e-seal"), payload.seals);
      byId("e-party").value = "buyer";

      var select = byId("order");
      var previous = orderId;
      clear(select);
      option(select, "", "— choose an order —");
      payload.orders.forEach(function (row) {
        option(select, row.order, row.buyer + " · " + (row.po ? row.po + " · " : "") + row.style);
      });
      if (previous && payload.orders.some(function (row) { return row.order === previous; })) {
        select.value = previous;
      } else if (payload.orders.length === 1) {
        select.value = payload.orders[0].order;
      }
      orderId = select.value;

      renderPlan(payload.defaultRequired);
      renderSetup();
      shapeEntryForm();
      return refresh();
    }).catch(fail);
  }

  /* ---------- wiring ---------- */

  Array.prototype.forEach.call(document.querySelectorAll("[data-tab]"), function (button) {
    button.addEventListener("click", function () { showTab(button.getAttribute("data-tab")); });
  });
  byId("order").addEventListener("change", function () {
    orderId = byId("order").value;
    flash("");
    refresh();
  });
  byId("asof").addEventListener("change", function () { load(); });
  byId("e-kind").addEventListener("change", shapeEntryForm);
  byId("entry-form").addEventListener("submit", submitEntry);
  byId("order-form").addEventListener("submit", submitOrder);
  byId("s-save").addEventListener("click", function () {
    api("PUT", "/api/settings", { author: byId("s-author").value }).then(function () {
      flash("Saved.", "ok");
      return load();
    }).catch(fail);
  });

  load();
})();
