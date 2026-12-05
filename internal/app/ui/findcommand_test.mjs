/*
 * findcommand_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Help ▸ Find a command…
 *
 * A word typed, every menu entry that has to do with it, and the one chosen
 * shown in its menu. Every entry, because one word is often several
 * commands and which is wanted depends on what somebody is about to do.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const src = appSource();
const html = readFileSync(new URL("./index.html", import.meta.url), "utf8");
const i18n = readFileSync(new URL("./i18n.js", import.meta.url), "utf8");
const grab = (name) => {
  const m = src.match(new RegExp("^(?:async )?function " + name + "\\([\\s\\S]*?^}", "m"));
  if (!m) throw new Error("app.js has no " + name);
  return m[0];
};
const { findFold, findCommands, findPath } = new Function(
  [grab("findFold"), grab("findCommands"), grab("findPath")].join("\n") +
  "\nreturn { findFold, findCommands, findPath };")();

// A corner of the menus, in the order they have it.
const MENUS = [
  { action: "repeat-last", label: "Repeat the last command", path: ["Edit"], also: "" },
  { action: "insert-text", label: "Text…", path: ["Insert"], also: "Write a word over the music" },
  { action: "repeat-open", label: "Open a repeat before this bar", path: ["Insert", "Repeat"], also: "" },
  { action: "repeat-close", label: "Close a repeat after this bar", path: ["Insert", "Repeat"], also: "" },
  { action: "ending-1", label: "First ending", path: ["Insert", "Repeat"], also: "" },
  { action: "bar-repeat", label: "Play this bar again", path: ["Bar"], also: "" },
  { action: "transpose", label: "Transpose…", path: ["Score"], also: "" },
  { action: "set-lyrics", label: "Lyrics…", path: ["Staff"], also: "" },
  { action: "tab-transposition", label: "Tab transposition…", path: ["Staff"], also: "" },
];
const names = (q) => findCommands(MENUS, q).map((e) => e.action);

test("one word finds every entry that has to do with it, wherever it says so", () => {
  // In its name, in the menu it is under, and by what it does.
  assert.deepEqual(names("repeat").sort(),
    ["bar-repeat", "ending-1", "repeat-close", "repeat-last", "repeat-open"].sort());
  // Nothing typed finds nothing: the window opens empty, not on three
  // hundred lines.
  assert.deepEqual(names(""), []);
  assert.deepEqual(names("   "), []);
  assert.deepEqual(names("xylophone"), []);
});

test("the ones that begin with the word come first, then the menus' own order", () => {
  const got = names("repeat");
  // Named for it, then a word of its name, then those only filed under it.
  assert.equal(got[0], "repeat-last");
  assert.deepEqual(got.slice(1, 3), ["repeat-open", "repeat-close"]);
  assert.ok(got.indexOf("ending-1") > got.indexOf("repeat-close"),
    "an entry merely filed under Repeat came before one named for it");
  // "trans" is the start of one and a word of the other.
  assert.deepEqual(names("trans"), ["transpose", "tab-transposition"]);
});

test("several words narrow it, in any order", () => {
  assert.deepEqual(names("close repeat"), ["repeat-close"]);
  assert.deepEqual(names("repeat close"), ["repeat-close"]);
  assert.deepEqual(names("insert repeat ending"), ["ending-1"]);
});

test("a command is found by what else it is called", () => {
  // The shortcuts window's words for it, which are often the plain ones.
  assert.deepEqual(names("word over the music"), ["insert-text"]);
  assert.deepEqual(names("text"), ["insert-text"]);
});

test("capitals, accents and the dots after a name do not matter", () => {
  assert.equal(findFold("Répétition…"), "repetition");
  assert.deepEqual(names("LYRICS"), ["set-lyrics"]);
  assert.deepEqual(names("lyrics…"), ["set-lyrics"]);
  const french = [{ action: "x", label: "Répétition…", path: ["Insérer"], also: "" }];
  assert.equal(findCommands(french, "repetition").length, 1);
  assert.equal(findCommands(french, "inserer").length, 1);
});

test("where an entry is, is said as the menus say it", () => {
  assert.equal(findPath(MENUS[3]), "Insert ▸ Repeat ▸ Close a repeat after this bar");
  assert.equal(findPath(MENUS[6]), "Score ▸ Transpose…");
});

test("it is on the Help menu, has its window, and is left to the system on a Mac", () => {
  assert.match(html, /data-menu="help"[\s\S]*?<button data-action="find-command" data-page-menus>/);
  assert.match(html, /<dialog id="findcmd">[\s\S]*?id="findcmd-input"[\s\S]*?id="findcmd-list"[\s\S]*?<\/dialog>/);
  assert.ok(src.includes('case "find-command": await findCommandDialog(); break;'));
  // The application's menu bar is the system's, which finds and points at
  // its own entries: this one is not handed to it, and the bar is told
  // which of its menus is Help.
  const tree = src.slice(src.indexOf("window.gscoreMenuTree = "));
  assert.ok(tree.includes("node.dataset.pageMenus !== undefined && nativeApplication()"),
    "the entry is put on a menu bar that already has the system's own search");
  assert.ok(tree.includes('id: m.dataset.menu || ""'), "the application is not told which menu is which");
  for (const s of ["Find a command…", "Find a command", "Nothing on the menus goes by that."]) {
    assert.ok(i18n.includes(`"${s}":`), `${s} has no French`);
  }
});

test("showing an entry opens its menus and rings it with the guide's ring", () => {
  const show = grab("findShow");
  assert.ok(show.includes("firstScoreMenuTarget(e.action)"), "it does not look for the entry the way the guide does");
  assert.ok(show.includes("findPress(target)"), "it does not open the menu the entry is in");
  assert.ok(show.includes("firstScoreRing({ menu: e.action })"), "it does not ring the entry");
  // Said in words as well, for the menus no page can open.
  assert.ok(show.includes("status(findPath(e)"));
  // Both halves of the gesture: one menu bar opens on the press and the
  // other on the click.
  const press = grab("findPress");
  assert.ok(press.includes('"mousedown"') && press.includes('"click"'));
});
