/*
 * tabstrip_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The strip of tabs stays where it is put.
 *
 * With more tabs than fit, the strip scrolls. It was brought back to the
 * tab in front every time it was drawn — which is every time a score says
 * its name, and every time the window takes the keys — so a strip scrolled
 * along by hand to find a tab jumped back under the pointer and the press
 * meant for one tab opened another. It moves now when a tab is chosen and
 * when one of its two arrows is pressed, and at no other time.
 *
 * And Command or Control with W closes the tab in front, from wherever the
 * keys are.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const tabs = readFileSync(new URL("./tabs.js", import.meta.url), "utf8");
const page = readFileSync(new URL("./tabs.html", import.meta.url), "utf8");
const src = appSource();

const grab = (name) => {
  const m = tabs.match(new RegExp("^  function " + name + "\\([\\s\\S]*?^  }", "m"));
  if (!m) throw new Error("the strip has no " + name);
  return m[0];
};

test("drawing the strip does not move it", () => {
  const render = grab("render");
  assert.equal(render.includes("scrollIntoView"), false, "the strip is scrolled every time it is drawn");
  assert.equal(render.includes("reveal("), false, "the strip is scrolled every time it is drawn");
  assert.equal(tabs.includes(".scrollIntoView"), false,
    "scrollIntoView moves everything that scrolls, the page included");
  // Nor are the tabs taken out and put back unless they are different ones.
  assert.match(render, /if \(want\.length !== row\.children\.length \|\| want\.some\(\(el, i\) => row\.children\[i\] !== el\)\) \{\s*row\.replaceChildren\(\.\.\.want\);/);
});

test("a tab brought to the front is brought into sight, and only then", () => {
  const select = grab("select");
  assert.match(select, /if \(changed\) \{[\s\S]*?reveal\(tab\);/);
  assert.equal(tabs.split("reveal(").length - 1, 2, "something else moves the strip");

  // reveal, against a row 400 wide beginning at 100.
  const reveal = (tabLeft, tabRight, scrolled) => {
    const row = { scrollLeft: scrolled, getBoundingClientRect: () => ({ left: 100, right: 500 }) };
    new Function("row", grab("reveal") + "\nreturn reveal;")(row)(
      { el: { getBoundingClientRect: () => ({ left: tabLeft, right: tabRight }) } });
    return row.scrollLeft;
  };
  assert.equal(reveal(200, 300, 250), 250, "a tab in sight moved the strip");
  assert.equal(reveal(40, 140, 250), 250 - 68, "a tab off the left is not brought in whole");
  assert.equal(reveal(460, 560, 250), 250 + 68, "a tab off the right is not brought in whole");
});

test("there is an arrow at each end where the tabs do not all fit", () => {
  assert.ok(tabs.includes("strip.append(earlier, row, later);"));
  // arrows, against rows of different fullness.
  const state = (scrollWidth, clientWidth, scrollLeft) => {
    const row = { scrollWidth, clientWidth, scrollLeft };
    const earlier = {}, later = {};
    new Function("row", "earlier", "later", grab("arrows") + "\nreturn arrows;")(row, earlier, later)();
    return [earlier.hidden, earlier.disabled, later.hidden, later.disabled];
  };
  // Everything fits: no arrows at all.
  assert.deepEqual(state(600, 600, 0), [true, true, true, true]);
  // More than fits: both shown, each greyed at the end it leads to.
  assert.deepEqual(state(1500, 600, 0), [false, true, false, false]);
  assert.deepEqual(state(1500, 600, 400), [false, false, false, false]);
  assert.deepEqual(state(1500, 600, 900), [false, false, false, true]);
  // And they are drawn, beside a row that is what scrolls.
  assert.match(page, /\.tabs-row \{[\s\S]*?overflow-x: auto;/);
  assert.ok(page.includes('.tabs-arrow.later::before { content: "›"; }'));
});

test("Command or Control with W closes the tab in front", () => {
  const closesTab = new Function(grab("closesTab") + "\nreturn closesTab;")();
  const key = (o) => ({ key: "w", metaKey: false, ctrlKey: false, shiftKey: false, altKey: false, ...o });
  assert.equal(closesTab(key({ metaKey: true })), true);
  assert.equal(closesTab(key({ ctrlKey: true, key: "W" })), true);
  assert.equal(closesTab(key({})), false, "a w by itself closes the tab");
  assert.equal(closesTab(key({ metaKey: true, shiftKey: true })), false);
  assert.equal(closesTab(key({ ctrlKey: true, altKey: true })), false);
  assert.equal(closesTab(key({ metaKey: true, key: "s" })), false);

  // The last tab is the window, which is the application's to close.
  assert.match(grab("closeFront"), /if \(tabs\.length < 2\) \{\s*native\("close-window"\);\s*return;\s*\}\s*void closeTab\(active\);/);
  // From the strip itself, and from the editor in a tab, which has the keys
  // while it is being worked in — before it turns keys away from a word
  // being typed, and not under a question.
  assert.match(tabs, /if \(closesTab\(e\)\) \{\s*e\.preventDefault\(\);\s*closeFront\(\);/);
  assert.ok(src.includes("const closing = !!(tabsHost && tabsHost.closesTab && tabsHost.closesTab(e));"));
  assert.ok(src.includes('if (!closing && e.target.matches("input, textarea")) return;'),
    "it does not close the tab while a word is being typed");
  assert.match(src, /if \(document\.querySelector\("dialog\[open\]"\)\) return;\s*(?:\/\/[^\n]*\n\s*)*if \(closing\) \{\s*e\.preventDefault\(\);\s*tabsHost\.closeFront\(window\);\s*return;/,
    "a tab is closed from under a question, or before a key can be caught");
});
