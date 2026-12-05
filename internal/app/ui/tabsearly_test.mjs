/*
 * tabsearly_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A score double-clicked in the Finder, with Gscore not running.
 *
 * The application starts, loads the page, and the moment the page has
 * finished loading hands it the file: "open-path:/the/score.gscore". The
 * page's tabs are made a little after that, once the server has said what
 * is open — and a command that arrived with no tab in front was dropped.
 * Gscore came up on an empty score, and the same file opened from the
 * Finder a second time, with Gscore now running, opened.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";

const src = readFileSync(new URL("./tabs.js", import.meta.url), "utf8");

// The two pieces of the page this is about, lifted out of it: what takes a
// command from the application, and what brings a tab to the front.
const command = src.match(/window\.gscoreCommand = \(name\) => \{[\s\S]*?\n  \};/);
const select = src.match(/\n  function select\(tab\) \{[\s\S]*?\n  \}\n/);
assert.ok(command && select, "tabs.js no longer has gscoreCommand and select as they were");

function page() {
  const window = {};
  const make = new Function("window", "render", "native", "copyMenus", "reveal", `
    let active = null;
    const early = [];
    ${command[0]}
    ${select[0]}
    return { select, front: () => active };`);
  return { window, ...make(window, () => {}, () => {}, () => {}, () => {}) };
}

// A tab whose editor has, or has not yet, said it can be talked to.
function tab(ready) {
  const heard = [];
  return {
    heard, ready, waiting: [], name: "",
    frame: { contentWindow: { focus() {}, gscoreCommand: (n) => heard.push(n) } },
  };
}

test("a file handed over before there is a tab is opened when the first tab is up", () => {
  const p = page();
  p.window.gscoreCommand("open-path:/scores/tune.gscore");
  const first = tab(false);
  p.select(first);
  // The editor in the tab is not up yet either, so it waits there for it —
  // which is the queue the tab's own "ready" empties.
  assert.deepEqual(first.waiting, ["open-path:/scores/tune.gscore"],
    "the score the Finder asked for was dropped");
  assert.deepEqual(first.heard, []);
});

test("and straight away where the editor in that tab is already up", () => {
  const p = page();
  p.window.gscoreCommand("open-path:/scores/a.gscore");
  p.window.gscoreCommand("open-path:/scores/b.gscore");
  const first = tab(true);
  p.select(first);
  assert.deepEqual(first.heard, ["open-path:/scores/a.gscore", "open-path:/scores/b.gscore"]);
});

test("it is asked for once, not again at every change of tab", () => {
  const p = page();
  p.window.gscoreCommand("open-path:/scores/tune.gscore");
  const first = tab(true), second = tab(true);
  p.select(first);
  p.select(second);
  p.select(first);
  assert.equal(first.heard.length, 1);
  assert.equal(second.heard.length, 0);
});

test("with a tab in front a command goes to it as it always did", () => {
  const p = page();
  const first = tab(true);
  p.select(first);
  p.window.gscoreCommand("save");
  assert.deepEqual(first.heard, ["save"]);
});
