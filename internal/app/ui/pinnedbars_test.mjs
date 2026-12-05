/*
 * pinnedbars_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A bar's number is written over the top staff of its system, which is out
 * of sight from the bottom of a score of twenty staves. So the numbers
 * follow: along the top of the view, each over its barline, while the
 * system they belong to is crossing the top of the view and its own
 * numbers are above it — and never at the same time as the real ones.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const src = appSource();
const html = readFileSync(new URL("./index.html", import.meta.url), "utf8");
const css = readFileSync(new URL("./style.css", import.meta.url), "utf8");

const m = src.match(/^function pinnedBarNumbers\([\s\S]*?^}/m);
const pinnedBarNumbers = new Function(m[0] + "\nreturn pinnedBarNumbers;")();

// A system of twenty staves, each four spaces tall and ten apart, with four
// bars across it at 0, 40, 80 and 120.
const hits = [];
for (let part = 0; part < 20; part++) {
  for (let bar = 0; bar < 4; bar++) {
    hits.push({ part, measure: bar, x0: bar * 40, x1: bar * 40 + 40, staffTop: 10 + part * 10, staffHeight: 4 });
  }
}
// A view sixty spaces tall and a hundred and fifty wide, from a given top.
const view = (top, more) => ({
  top, bottom: top + 60, left: 0, right: 150, over: 3, room: 4, apart: 10, ...more,
});

test("with the top staff in sight the numbers are the page's own", () => {
  assert.deepEqual(pinnedBarNumbers(hits, view(0)), []);
  // Still there when the number is in sight and only just: it stands three
  // spaces over a staff that begins at ten.
  assert.deepEqual(pinnedBarNumbers(hits, view(7)), []);
});

test("scrolled down to the lower staves, every bar in sight is numbered along the top", () => {
  const got = pinnedBarNumbers(hits, view(120));
  assert.deepEqual(got.map((b) => [b.measure, b.x]), [[0, 0], [1, 40], [2, 80], [3, 120]]);
  // As soon as the page's own are gone, and not before.
  assert.equal(pinnedBarNumbers(hits, view(8)).length, 4);
});

test("only the bars across the view, and not one number on top of another", () => {
  // Scrolled along: the first bar is off to the left and the last to the right.
  const got = pinnedBarNumbers(hits, view(120, { left: 30, right: 100 }));
  assert.deepEqual(got.map((b) => b.measure), [1, 2]);
  // Narrow bars: every number that has room, counted from the left.
  const narrow = pinnedBarNumbers(hits, view(120, { apart: 50 }));
  assert.deepEqual(narrow.map((b) => b.measure), [0, 2]);
});

test("a system that has gone by, or has not come yet, is not numbered", () => {
  // The system ends at 204: with the view below it there is nothing to say.
  assert.deepEqual(pinnedBarNumbers(hits, view(203)), []);
  assert.deepEqual(pinnedBarNumbers(hits, view(400)), []);
  // A second system under the first, whose own numbers are in sight.
  const two = [...hits, ...hits.map((h) => ({ ...h, measure: h.measure + 4, staffTop: h.staffTop + 300 }))];
  const got = pinnedBarNumbers(two, view(270));
  assert.deepEqual(got, [], "a system whose numbers are on the page was numbered again");
  // And scrolled into the second, it is the second's bars that are numbered.
  assert.deepEqual(pinnedBarNumbers(two, view(400)).map((b) => b.measure), [4, 5, 6, 7]);
  assert.deepEqual(pinnedBarNumbers([], view(120)), []);
  assert.deepEqual(pinnedBarNumbers(null, view(120)), []);
});

test("they are on the page, pinned at the top and moving across with the music", () => {
  assert.ok(html.includes('<div id="bar-numbers" aria-hidden="true" hidden></div>'));
  const rule = css.match(/#bar-numbers \{[\s\S]*?\}/)[0].replace(/\/\*[\s\S]*?\*\//g, "");
  assert.ok(rule.includes("position: sticky;") && rule.includes("top: 0;"));
  assert.equal(/\bleft:/.test(rule), false, "pinned at the left as well, they lag behind the music");
  assert.ok(rule.includes("pointer-events: none;"), "they are in the way of the music under them");
  // Redrawn wherever the view moves or the score is drawn again.
  assert.ok(src.split("drawBarNumbers();").length - 1 >= 4);
  // And numbered as the bars are numbered everywhere else.
  assert.ok(src.includes("const n = String(barNumberOf(b.measure));"));
});
