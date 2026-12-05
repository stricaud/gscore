/*
 * app-find.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Finding a command: Help ▸ Find a command…
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- finding a command ---------- */

// There are three hundred commands on the menus and nobody knows where all
// of them are. "Where is the repeat sign" is answered here: type a word,
// see every entry that has to do with it, choose one, and be shown where it
// lives — its menu opened and a ring round the entry, the same ring the
// guide to a first score points with.
//
// Every entry and not the best one. One word is often several commands,
// and which is wanted depends on what somebody is about to do: "repeat" is
// a barline, an ending, the sign for playing a bar again and the command
// that does the last thing over. They are listed with where each one is,
// which is what tells them apart.
//
// In the Mac application the menus are the system's, and so is this: its
// own Help menu searches the menu bar and points at what it finds. Nothing
// here can draw on a menu the page cannot see, so the entry is left off
// that menu and the system's field stands where it would have been. See
// gscoreMenuTree, and Menus.rebuild in the application.

// findFold is a word as it is matched: no capitals, no accents, no dots
// after it. "Repeat…" is found by "repeat", and "Répétition" too.
function findFold(s) {
  return String(s || "").normalize("NFD").replace(/[\u0300-\u036f]/g, "")
    .toLowerCase().replace(/[…\.]/g, "").trim();
}

// findEntries is every command on the menus as it can be looked for: what
// it is called, where it is, the key that does it, and the other words it
// goes by. Read off the menus as they stand, so it is in the language they
// are in and lists what they list.
function findEntries() {
  const out = [];
  for (const b of document.querySelectorAll("#menubar .menu [data-action]")) {
    if (b.hidden) continue;
    const action = b.dataset.action;
    const label = (b.querySelector("span")?.textContent || b.textContent || "").trim();
    if (!label) continue;
    const path = [];
    const menu = b.closest(".menu");
    if (menu) path.push((menu.querySelector(".menu-title")?.textContent || "").trim());
    const sub = b.closest(".submenu");
    if (sub) path.push((sub.querySelector(".submenu-title span")?.textContent || "").trim());
    // The key that does it, and what the shortcuts window calls it, which
    // is often the same thing said the long way: "Text…" is "Write a word
    // over the music" there, and either may be what somebody types.
    const binding = (typeof KEY_BINDINGS !== "undefined" ? KEY_BINDINGS : [])
      .find((k) => k.menu === action || k.id === action);
    const key = (b.querySelector("kbd")?.textContent || "").trim() ||
      (binding ? shortcutText(keyFor(binding), true) : "");
    out.push({
      action, label, path: path.filter(Boolean), key,
      also: binding ? t(binding.label) : "",
      disabled: b.disabled,
    });
  }
  return out;
}

// findCommands is the entries a search finds, best first.
//
// Every word typed has to be somewhere in an entry — its name, where it
// is, or what else it is called. Then by where the first word landed: at
// the start of the name, at the start of a word of the name, anywhere in
// the name, and last in the menu it is under or its other name. Entries
// that tie keep the order the menus have them in, which is an order
// somebody has already seen.
function findCommands(entries, query) {
  const words = findFold(query).split(/\s+/).filter(Boolean);
  if (!words.length) return [];
  const found = [];
  entries.forEach((e, at) => {
    const name = findFold(e.label);
    const where = findFold(e.path.join(" "));
    const also = findFold(e.also);
    const all = name + " " + where + " " + also + " " + findFold(e.action.replace(/-/g, " "));
    if (!words.every((w) => all.includes(w))) return;
    const first = words[0];
    let rank = 3;
    if (name.startsWith(first)) rank = 0;
    else if (name.split(/\s+/).some((w) => w.startsWith(first))) rank = 1;
    else if (name.includes(first)) rank = 2;
    found.push({ e, rank, at });
  });
  found.sort((a, b) => a.rank - b.rank || a.at - b.at);
  return found.map((f) => f.e);
}

// findPath is where an entry is, as words: "Insert ▸ Repeat ▸ Close a
// repeat after this bar".
function findPath(e) {
  return [...e.path, e.label].join(" ▸ ");
}

// What is being pointed at, and the clock that keeps the ring on it.
let findPointing = null;

// findStopPointing takes the ring away.
function findStopPointing() {
  if (!findPointing) return;
  clearInterval(findPointing.clock);
  const elsewhere = findPointing.elsewhere;
  findPointing = null;
  if (typeof firstScoreHideRings === "function") firstScoreHideRings(null);
  // The keys back to the score, where the menu was the bar over the tabs:
  // see findShow, which lent them to it.
  if (elsewhere) {
    try { window.focus(); } catch (_) { /* a frame that may not ask */ }
  }
}

// findPress is a press and a click on something, for the page it is in.
//
// Both, because the two menu bars open on different halves of the gesture:
// the editor's own on the click, the bar over the tabs on the press.
function findPress(el) {
  const view = el.ownerDocument.defaultView || window;
  for (const kind of ["mousedown", "click"]) {
    el.dispatchEvent(new view.MouseEvent(kind, { bubbles: true, cancelable: true, button: 0 }));
  }
}

// findShow shows where a command is: opens the menu it is in, and the
// submenu inside that where there is one, and rings the entry.
//
// The menus are opened by pressing what a person would press, one after
// another, so whatever a menu does as it opens — reading again what the
// score in front offers, drawing its pictures — it does.
async function findShow(e) {
  findStopPointing();
  status(findPath(e) + (e.key ? "  (" + e.key + ")" : ""));
  if (typeof firstScoreMenuTarget !== "function") return;
  const isEntry = (el) => !!el && el.dataset && el.dataset.action === e.action;
  let elsewhere = false;
  for (let step = 0; step < 4; step++) {
    const target = firstScoreMenuTarget(e.action);
    // The menus are not the page's to open: the status line has said where.
    if (!target) return;
    // The bar over the tabs is another page, and it shuts its menus when
    // it stops being the one in front — which it has to be, first, to
    // stop being. Opened from in here with the score still in front, its
    // menu had nothing to tell it to close and stayed open over the music
    // whatever was clicked.
    const view = target.ownerDocument.defaultView;
    if (view && view !== window && !elsewhere) {
      elsewhere = true;
      try { view.focus(); } catch (_) { /* it opens all the same */ }
    }
    if (isEntry(target)) break;
    findPress(target);
    await new Promise((r) => setTimeout(r, 80));
  }
  if (!isEntry(firstScoreMenuTarget(e.action))) return;
  // The ring, kept where the entry is for as long as its menu is open, and
  // gone with the menu. The guide to a first score has the ring while it is
  // up; this does not take it from it.
  const guiding = () => typeof firstScore !== "undefined" && firstScore.open;
  const draw = () => {
    if (!findPointing) return;
    if (!isEntry(firstScoreMenuTarget(e.action))) {
      findStopPointing();
      return;
    }
    if (!guiding()) firstScoreRing({ menu: e.action });
  };
  findPointing = { action: e.action, elsewhere, clock: setInterval(draw, 250) };
  draw();
}

// findCommandDialog is the window: a line to type in and what it finds.
async function findCommandDialog() {
  findStopPointing();
  const dlg = $("#findcmd");
  const input = $("#findcmd-input");
  const list = $("#findcmd-list");
  const none = $("#findcmd-none");
  const entries = findEntries();
  let found = [];
  let at = 0;
  let chosen = null;

  const draw = () => {
    list.textContent = "";
    found.slice(0, 40).forEach((e, i) => {
      const li = document.createElement("li");
      const b = document.createElement("button");
      b.type = "button";
      b.className = "findcmd-row" + (i === at ? " on" : "");
      const name = document.createElement("b");
      name.textContent = e.label;
      const where = document.createElement("span");
      where.className = "findcmd-where";
      where.textContent = e.path.join(" ▸ ");
      b.append(name, where);
      if (e.key) {
        const key = document.createElement("kbd");
        key.textContent = e.key;
        b.append(key);
      }
      b.addEventListener("click", () => {
        chosen = e;
        dlg.close();
      });
      li.append(b);
      list.append(li);
    });
    none.hidden = !input.value.trim() || found.length > 0;
    list.querySelector(".on")?.scrollIntoView?.({ block: "nearest" });
  };
  const search = () => {
    found = findCommands(entries, input.value);
    at = 0;
    draw();
  };
  input.oninput = search;
  // The arrows move down the list and Return takes the one they are on,
  // without the hand leaving the line it is typing in.
  input.onkeydown = (ev) => {
    if (ev.key === "ArrowDown" || ev.key === "ArrowUp") {
      ev.preventDefault();
      if (!found.length) return;
      const n = Math.min(found.length, 40);
      at = (at + (ev.key === "ArrowDown" ? 1 : n - 1)) % n;
      draw();
    } else if (ev.key === "Enter") {
      ev.preventDefault();
      if (!found.length) return;
      chosen = found[at];
      dlg.close();
    }
  };
  $("#findcmd-close").onclick = () => dlg.close();

  input.value = "";
  search();
  await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve();
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
    input.focus();
  });
  if (chosen) await findShow(chosen);
}
