/*
 * app-parts.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The files opened before, the parts of a score, and the scripts in the plugins folder.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- the files opened before ---------- */

// The paths behind the numbered commands, in the order the menu shows them.
let recentPaths = [];

// loadRecent fills the Open recent submenu.
//
// Rebuilt from the server each time rather than kept in step by hand: the
// list belongs to the program and not to this window, and a second window —
// or the same one after an hour of work — would otherwise be offering a
// list that was true when it opened.
async function loadRecent() {
  const menu = $("#recent-menu");
  const items = $("#recent-items");
  if (!menu || !items) return;

  let files = [];
  try {
    const res = await fetch("/api/recent");
    if (res.ok) files = (await res.json()).files || [];
  } catch (_) {
    /* no list is the same as an empty one */
  }

  recentPaths = files.map((f) => f.path);
  items.innerHTML = "";
  const item = (label, command, title) => {
    const b = document.createElement("button");
    b.innerHTML = "<span></span>";
    b.querySelector("span").textContent = label;
    if (command) {
      b.dataset.action = command;
      // Wired here and not by setupMenus, which ran before these existed.
      // The name is also what the application's own menu bar sends, so
      // both ways of picking a file reach the same command.
      b.addEventListener("click", () => {
        if (b.disabled) return;
        closeMenus();
        void action(command);
      });
    }
    if (title) b.title = title;
    items.append(b);
    return b;
  };

  if (files.length === 0) {
    item("Nothing opened yet", "").disabled = true;
  } else {
    files.forEach((f, i) => {
      // The whole path in the tooltip, where the name alone would not say
      // which file this is: two folders of parts both hold "Flute.xml".
      item(f.name, "open-recent-" + i, f.path);
    });
    items.append(document.createElement("hr"));
    item("Clear the list", "clear-recent");
  }
  // The native menu bar is built from this one, so it has to be told that
  // what it copied has changed.
  rebuildNativeMenus();
}

/* ---------- the parts ---------- */

// The parts, as the server last read them off the score, and which one is
// being shown. -1 is the score itself.
let sheets = [];
let showingSheet = -1;

// loadSheets fills the Parts menu.
//
// Built from the score rather than from the markup, because which parts
// there are is a fact about the score: a quartet has four and a song has
// none, and nothing in a menu written by hand could know that.
async function loadSheets() {
  const items = $("#parts-items");
  if (!items) return;

  sheets = [];
  showingSheet = -1;
  try {
    const res = await fetch("/api/sheets");
    if (res.ok) {
      const d = await res.json();
      sheets = d.sheets || [];
      showingSheet = d.showing ?? -1;
    }
  } catch (_) {
    /* a score with no parts is the same as none read */
  }

  items.innerHTML = "";
  const item = (label, command, title) => {
    const b = document.createElement("button");
    b.innerHTML = "<span></span>";
    b.querySelector("span").textContent = label;
    if (command) {
      b.dataset.action = command;
      b.addEventListener("click", () => {
        if (b.disabled) return;
        closeMenus();
        void action(command);
      });
    }
    if (title) b.title = title;
    items.append(b);
    return b;
  };

  // The score is the first thing on the list and is a part of nothing: it
  // is what you come back to, and it has to be as easy to reach as any of
  // them.
  const score = item("Full score", "show-score");
  if (showingSheet < 0) tickItem(score);

  if (!sheets.length) {
    items.append(document.createElement("hr"));
    item("Make a part for every player", "make-parts");
  } else {
    items.append(document.createElement("hr"));
    sheets.forEach((s, i) => {
      const staves = s.staves.length === 1
        ? "staff " + (s.staves[0] + 1)
        : "staves " + s.staves.map((n) => n + 1).join(" and ");
      const b = item(s.name, "show-part-" + i, staves);
      if (i === showingSheet) tickItem(b);
    });
    items.append(document.createElement("hr"));
    // Only while a part is on the screen: it is about that part, and an
    // entry that answers "turn to a part first" is worse than no entry.
    const setup = item("Part setup…", "part-setup");
    if (showingSheet < 0) setup.disabled = true;
  }

  // These were made after the menus were drawn, so they have no pictures
  // beside them yet.
  syncMenuIcons();
  rebuildNativeMenus();
}

// partSetupDialog is what one part wants of its own page.
//
// Only the few things that are a part's and not the score's. Everything
// else a part can want differently — its spacing, its bar numbers, where
// its lines end — is set in the window that already sets those: those
// windows write to whichever document is on the screen, which is the only
// rule anybody could guess and means there is one spacing window and not
// two.
async function partSetupDialog() {
  if (showingSheet < 0) {
    status("Turn to a part first — this is the full score");
    return;
  }
  const dlg = $("#part-setup");
  if (!dlg) return;
  const sh = sheets[showingSheet];
  if (!sh) return;

  $("#part-setup h2").textContent = sh.name;
  $("#part-name").value = sh.name;
  $("#part-staves").value = sh.staves.map((n) => n + 1).join(", ");
  $("#part-size").value = sh.staffSpace || "";
  $("#part-multirest").checked = !!sh.multiRests;

  // Which staves there are to choose from, named, so that "1, 2" is a
  // choice rather than a guess.
  const names = (state.info?.parts || [])
    .map((p, i) => (i + 1) + " " + (p.name || "Staff " + (i + 1)));
  $("#part-staves-hint").textContent = names.length
    ? "Of " + names.join(", ")
    : "";

  drawCues(sh);
  drawVoicing(sh);
  if (!dlg.open) dlg.showModal();
}

// drawVoicing fills the voicing controls from the part.
//
// One staff at a time, because a rule is about a staff: a part printing a
// flute staff and a piccolo staff takes the bottom note of one and all of
// the other. The staff picker holds the part's own staves and nobody
// else's — a rule about a staff this part does not print would do nothing.
function drawVoicing(sh) {
  const pick = $("#voice-staff");
  if (!pick) return;
  const names = state.info?.parts || [];
  pick.innerHTML = (sh.staves || []).map((n) =>
    `<option value="${n}">${escapeHTML((n + 1) + " " + (names[n]?.name || "Staff " + (n + 1)))}</option>`
  ).join("");
  showVoicingFor(sh);
}

// voicingOf is the rule a part has for a staff, or the empty rule.
function voicingOf(sh, staff) {
  return (sh.voicing || []).find((v) => v.staff === staff) ||
    { staff, pick: "all", nth: [], fromBottom: false, single: false, layer: 0 };
}

// showVoicingFor puts one staff's rule into the controls.
function showVoicingFor(sh) {
  const staff = Number($("#voice-staff")?.value ?? -1);
  if (!Number.isInteger(staff) || staff < 0) return;
  const v = voicingOf(sh, staff);
  $("#voice-pick").value = v.pick || "all";
  $("#voice-nth").value = (v.nth || []).join(", ");
  $("#voice-from").value = v.fromBottom ? "bottom" : "top";
  $("#voice-single").checked = !!v.single;
  $("#voice-layer").value = String(v.layer || 0);
  syncVoicingRows();
}

// syncVoicingRows hides the controls that only mean something for a rule
// counting notes through a chord.
function syncVoicingRows() {
  const nth = $("#voice-pick")?.value === "nth";
  const row = $("#voice-nth-row");
  const single = $("#voice-single-row");
  if (row) row.hidden = !nth;
  if (single) single.hidden = !nth;
  // The warning is about a part whose notes are chosen, whichever way.
  const chosen = ($("#voice-pick")?.value || "all") !== "all" ||
    Number($("#voice-layer")?.value || 0) > 0;
  const note = $("#voice-note");
  if (note) note.hidden = !chosen;
}

// applyVoicing sends the rule for the staff on show.
async function applyVoicing() {
  if (showingSheet < 0) return true;
  const staff = Number($("#voice-staff")?.value ?? -1);
  if (!Number.isInteger(staff) || staff < 0) return true;

  const q = new URLSearchParams({
    at: String(showingSheet), voice: String(staff),
    pick: $("#voice-pick").value,
    layer: $("#voice-layer").value,
  });
  if ($("#voice-pick").value === "nth") {
    const nth = $("#voice-nth").value.trim();
    if (nth === "") {
      status("Say which notes of the chord — 2, or 1,3");
      return false;
    }
    q.set("nth", nth);
    if ($("#voice-from").value === "bottom") q.set("frombottom", "1");
    if ($("#voice-single").checked) q.set("single", "1");
  }
  const res = await fetch("/api/sheets?" + q, { method: "POST" });
  if (!res.ok) {
    status((await res.text()).trim());
    return false;
  }
  return true;
}

// drawCues lists what this part already cues, and offers the staves it
// could cue from.
//
// Not its own staves: the player can see their own line, and a cue of it
// would be the same bars printed twice.
function drawCues(sh) {
  const box = $("#part-cues");
  if (box) {
    box.innerHTML = "";
    if (!(sh.cues || []).length) {
      const p = document.createElement("p");
      p.className = "small";
      p.textContent = "None yet.";
      box.append(p);
    }
    (sh.cues || []).forEach((c, i) => {
      const row = document.createElement("div");
      row.className = "tempo-bar";
      const what = document.createElement("span");
      const last = c.at + c.bars;
      what.textContent = c.label + ", bar" + (c.bars === 1 ? " " : "s ") +
        (c.bars === 1 ? String(c.at + 1) : (c.at + 1) + "–" + last);
      const go = document.createElement("button");
      go.type = "button";
      go.textContent = "Take it away";
      go.addEventListener("click", () => void removeCue(i));
      row.append(what, go);
      box.append(row);
    });
  }

  const from = $("#cue-from");
  if (from) {
    const own = new Set(sh.staves);
    from.innerHTML = "";
    (state.info?.parts || []).forEach((p, i) => {
      if (own.has(i)) return;
      const o = document.createElement("option");
      o.value = String(i);
      o.textContent = p.name || "Staff " + (i + 1);
      from.append(o);
    });
    from.disabled = from.options.length === 0;
  }
  const bar = $("#cue-bar");
  if (bar && !bar.value) bar.value = "1";
  const add = $("#cue-add");
  if (add) add.disabled = !from || from.options.length === 0;
}

async function addCue() {
  if (showingSheet < 0) return;
  const q = new URLSearchParams({
    at: String(showingSheet),
    cue: $("#cue-from").value,
    bar: String(Math.max(0, Number($("#cue-bar").value || 1) - 1)),
    bars: $("#cue-bars").value || "2",
  });
  const res = await fetch("/api/sheets?" + q, { method: "POST" });
  if (!res.ok) {
    status((await res.text()).trim());
    return;
  }
  await loadSheets();
  drawCues(sheets[showingSheet]);
  await reopen();
  status("Cue added");
}

async function removeCue(i) {
  if (showingSheet < 0) return;
  const res = await fetch(
    "/api/sheets?at=" + showingSheet + "&uncue=" + i, { method: "POST" });
  if (!res.ok) {
    status((await res.text()).trim());
    return;
  }
  await loadSheets();
  drawCues(sheets[showingSheet]);
  await reopen();
  status("Cue taken away");
}

async function applyPartSetup() {
  if (showingSheet < 0) return;
  // The voicing first: it is a separate call, and sending it after the
  // rest would leave the dialog closed if it were the thing that failed.
  if (!await applyVoicing()) return;
  const q = new URLSearchParams({
    at: String(showingSheet),
    name: $("#part-name").value,
    staves: $("#part-staves").value,
    size: $("#part-size").value,
    multirest: $("#part-multirest").checked ? "1" : "0",
  });
  const res = await fetch("/api/sheets?" + q, { method: "POST" });
  if (!res.ok) {
    status((await res.text()).trim());
    return;
  }
  $("#part-setup")?.close();
  await loadSheets();
  // A different size, different staves or counted rests is a different
  // page, so the drawing has to be asked for again.
  await reopen();
  status("Part set");
}

async function removeShowingPart() {
  if (showingSheet < 0) return;
  const name = sheets[showingSheet]?.name || "that part";
  const sure = await confirmThat({
    title: `Take away the ${name} part?`,
    note: "The music stays in the score; it is the part that goes.",
    ok: "Take it away",
  });
  if (!sure) return;
  const res = await fetch("/api/sheets?at=" + showingSheet + "&remove=1",
                          { method: "POST" });
  if (!res.ok) {
    status((await res.text()).trim());
    return;
  }
  $("#part-setup")?.close();
  await loadSheets();
  await reopen();
  status("Took away " + name);
}

function setupPartDialog() {
  $("#part-apply")?.addEventListener("click", () => void applyPartSetup());
  $("#cue-add")?.addEventListener("click", () => void addCue());
  $("#part-remove")?.addEventListener("click", () => void removeShowingPart());

  // Turning to another staff shows that staff's rule rather than leaving
  // the one before it in the boxes, which would be read as this staff's
  // and applied to it on the way out.
  $("#voice-staff")?.addEventListener("change", () => {
    const sh = sheets[showingSheet];
    if (sh) showVoicingFor(sh);
  });
  $("#voice-pick")?.addEventListener("change", syncVoicingRows);
  $("#voice-layer")?.addEventListener("change", syncVoicingRows);
}

// tickItem marks the entry that is the one being shown. A list of things
// you can switch between has to say which one you are on.
function tickItem(b) {
  if (!b) return;
  const tick = document.createElement("kbd");
  tick.textContent = "✓";
  b.append(tick);
}

// showSheet puts a part on the screen, or the score.
//
// It is not an edit: which part is being looked at belongs to the window
// and not to the file, so nothing here makes the score unsaved.
async function showSheet(which) {
  const res = await fetch("/api/sheets?show=" + encodeURIComponent(which),
                          { method: "POST" });
  if (!res.ok) {
    status((await res.text()).trim());
    return;
  }
  await loadSheets();
  // The whole picture changes — a different number of staves, a different
  // size, bars of rest counted instead of drawn — so the cursor's bar is
  // no longer where it was and the layout has to be asked for again.
  await reopen();
  const name = which === "score" ? "the full score" : (sheets[which] || {}).name;
  status("Showing " + (name || "the full score"));
}

async function makeParts() {
  const res = await fetch("/api/sheets?make=1", { method: "POST" });
  if (!res.ok) {
    status((await res.text()).trim());
    return;
  }
  await loadSheets();
  status(sheets.length === 1
    ? "Made 1 part"
    : "Made " + sheets.length + " parts");
}

/* ---------- the scripts in the plugins folder ---------- */

// The plugins, as the server last read them out of the folder.
let plugins = [];
let pluginsFolder = "";

// loadPlugins fills the Scripts menu out of Gscore/plugins.
//
// Built from the folder rather than from a list the editor keeps, for the
// same reason the recent files are: the folder is the installation. A file
// dropped in there is on the menu next time the window opens, and a file
// deleted is gone, with nothing to register and nothing to tidy up.
//
// What each one is called comes out of a comment at the top of the file,
// which the server reads without running any of it. A menu built by
// executing what is in a folder to find out what it is called would be a
// menu that runs everything in the folder every time the editor starts.
async function loadPlugins() {
  const items = $("#scripts-items");
  if (!items) return;

  plugins = [];
  pluginsFolder = "";
  try {
    const res = await fetch("/api/plugins");
    if (res.ok) {
      const d = await res.json();
      plugins = d.plugins || [];
      pluginsFolder = d.folder || "";
    }
  } catch (_) {
    /* no folder is the same as an empty one */
  }

  items.innerHTML = "";
  const item = (label, command, title) => {
    const b = document.createElement("button");
    b.innerHTML = "<span></span>";
    b.querySelector("span").textContent = label;
    if (command) {
      b.dataset.action = command;
      // Wired here and not by setupMenus, which ran before these existed.
      b.addEventListener("click", () => {
        if (b.disabled) return;
        closeMenus();
        void action(command);
      });
    }
    if (title) b.title = title;
    items.append(b);
    return b;
  };

  // Only the ones that asked to be on a menu. A file with no @menu in it is
  // a half-written script, or one of the pieces another of them reads, and
  // either way it is in the folder on purpose and not on the menu.
  const onMenu = plugins.filter((p) => p.menu);
  if (!onMenu.length) {
    item("No scripts in the plugins folder", "").disabled = true;
  } else {
    for (const p of onMenu) {
      item(p.name, "plugin:" + p.file, p.about || p.file);
    }
  }
  items.append(document.createElement("hr"));
  // Where they live, said rather than opened: there is no asking the system
  // to show a folder from inside the page, and a path somebody can read is
  // more use than a menu entry that does nothing.
  item(pluginsFolder || "Scripts live in Gscore/plugins", "").disabled = true;
  item("Script console…", "console");

  // These were made after the menus were drawn, so they have no pictures
  // beside them yet. Half a column of pictures reads worse than none.
  syncMenuIcons();
  // The native menu bar is built from this one, so it has to be told that
  // what it copied has changed.
  rebuildNativeMenus();
}

// runPlugin runs one of them, with the console open on it.
//
// Open on it, which is the point: what ran is on the screen, in full, with
// whatever it said underneath. A plugin that reported five parallel fifths
// has somewhere to report them, and a plugin that did something surprising
// can be read afterwards to find out what.
//
// It runs, where a script carried by a score is only ever opened. The
// difference is whose file it is: a score arrives from anybody and may not
// run anything, and this folder is yours — putting a file in it is the
// consent, and clicking its name is the asking.
async function runPlugin(file) {
  const found = plugins.find((p) => p.file === file);
  if (!found) {
    status("There is no script called " + file + " in the plugins folder");
    return;
  }
  // Put it in the console box without opening the window, so that "Open in
  // the console" from the result panel has it there to read, and so that
  // opening the console after a plugin ran shows what ran.
  const source = $("#console-source");
  if (source) source.value = found.body;
  const name = $("#console-name");
  if (name) name.value = found.name;
  await runConsoleAndShow(found.body, found.name, found.about);
}

// setupScriptResult wires the corner panel's two buttons.
function setupScriptResult() {
  $("#script-result-again")?.addEventListener("click", () => {
    if (lastScript.source) {
      void runConsoleAndShow(lastScript.source, lastScript.name, lastScript.about);
    }
  });
  $("#script-result-open")?.addEventListener("click", () => {
    $("#script-result")?.close();
    const source = $("#console-source");
    if (source) source.value = lastScript.source;
    void openConsole();
  });
}

// documentName is what the score is called, with a star while there is work
// that is not on the disk. The window and the status line say the same thing
// because they are the same string.
//
// One movement of a file of several is called for both: the file it came
// out of and which part of it this is.
function documentName(i) {
  return (i.filename || "untitled") + (i.movement ? " — " + i.movement : "") +
    (i.unsaved ? " *" : "");
}

// documentLabel is what its tab says, where that is shorter than its name:
// a movement goes by its own title there, because fourteen tabs that all
// begin with the name of the file tell nobody which is which.
function documentLabel(i) {
  return i.movement ? i.movement + (i.unsaved ? " *" : "") : "";
}

// movementTabs is what an opening adds to its request to have the movements
// of a work opened one to a tab: asked for only where there are tabs to
// open them in. See movements.go in the core.
function movementTabs() {
  return tabsHost && tabsHost.sync ? "&tabs=1" : "";
}

// movementsOpened is which file's movements the tab strip has been told
// about, so that it is told once.
let movementsOpened = "";

// tellMovements has the tab strip find the other movements of the file this
// score is one of. They are scores of their own on the server by the time
// this one says it is a movement; the strip has only to look.
function tellMovements(i) {
  if (!i.movement || !tabsHost || !tabsHost.sync) return;
  if (movementsOpened === i.filename) return;
  movementsOpened = i.filename;
  void tabsHost.sync();
}

// tellNativeTitle gives the application the name to put in its title bar.
//
// The page is the only thing that knows: the application sets a title when
// it opens a file for you and then never hears about the editing, or about
// a file opened from inside the page. Everywhere but the Mac application
// nothing is listening and this does nothing.
function tellNativeTitle(name, label) {
  // A tab's name is its tab's, and the application hears it only for the
  // tab in front. See tabs.js.
  if (tabsHost) {
    tabsHost.title(window, name, label);
    return;
  }
  postToApplication("title:" + name);
}

// rebuildNativeMenus asks the application to read the page's menus again.
//
// Only the Mac application has a menu bar of its own and only it is
// listening; everywhere else this is nothing.
function rebuildNativeMenus() {
  if (tabsHost) {
    tabsHost.menus(window);
    return;
  }
  postToApplication("menus");
}

async function openRecent(path) {
  if (!(await offerToSave("Open another score"))) {
    status("Not opened: the score is as it was");
    return;
  }
  status("Opening " + path + "…");
  busy("Opening " + path + "…");
  try {
    const res = await openWithPassword((password) =>
      fetch("/api/openpath?path=" + encodeURIComponent(path) + movementTabs(), {
        method: "POST", headers: passwordHeader(password),
      }));
    if (!res) {
      status("Not opened");
      return;
    }
    if (!res.ok) {
      await couldNotOpen((await res.text()).trim());
      // Gone or unreadable: the list says so next time it is asked.
      await loadRecent();
      return;
    }
    // A slow answer carries its error in the body; see slowreply.go.
    const d = await res.json().catch(() => ({}));
    if (d.error) {
      await couldNotOpen(d.error);
      return;
    }
    await reopen();
    await loadRecent();
    status("Opened " + (state.info?.filename || path));
    if (d.warning && await scanNoteDialog(d.warning)) {
      await importByPath(path, path.split("/").pop(), "glyphs");
    }
  } finally {
    idle();
  }
}
