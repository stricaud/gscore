/*
 * recordtake_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Recording in time: a bar of clicks counts in, every key down and up is
 * noted against the first beat as it is heard, and the take goes to the
 * core when it is stopped. The rhythm is worked out there; this is the
 * page's half.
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
  if (!m) throw new Error("the editor has no " + name);
  return m[0];
};

test("the finest note is the toolbar's, between a quarter and a thirty-second", () => {
  const takeGrid = new Function(grab("takeGrid") + "\nreturn takeGrid;")();
  assert.equal(takeGrid("sixteenth"), "1/16");
  assert.equal(takeGrid("eighth"), "1/8");
  assert.equal(takeGrid("whole"), "1/4");
  assert.equal(takeGrid("64th"), "1/32");
  assert.equal(takeGrid("nonsense"), "1/16");
});

test("each key is noted down and up against the first beat as it is heard", () => {
  const sounded = [];
  const take = { downbeat: 10000, beatSeconds: 0.5, held: new Map(), notes: [] };
  const takeKey = new Function("take", "soundAsWritten",
    grab("takeKey") + "\nreturn takeKey;")(take, (w) => sounded.push(w.midi));
  takeKey(60, 90, 10010);   // a hair late
  takeKey(64, 90, 9990);    // a hair early
  takeKey(60, 0, 10450);
  takeKey(64, 0, 10480);
  takeKey(67, 90, 9500);    // a whole beat before the first: part of nothing
  takeKey(67, 0, 9600);
  takeKey(62, 0, 11000);    // let go and never pressed
  assert.deepEqual(take.notes.map((n) => [n.key, +n.on.toFixed(3), +n.off.toFixed(3)]),
    [[60, 0.01, 0.45], [64, -0.01, 0.48]]);
  // Heard as it is played: the keyboard may have no sound of its own.
  assert.deepEqual(sounded, [60, 64]);
});

test("keys go to the take while it records, presses and releases, from both kinds of keyboard", () => {
  assert.match(grab("onMidiMessage"), /if \(take\.on\) \{\s*if \(kind === 0x90 \|\| kind === 0x80\) takeKey\(note, kind === 0x90 \? velocity : 0, e\.timeStamp \|\| performance\.now\(\)\);\s*return;/);
  assert.match(src, /window\.gscoreMidiIn = \(note, velocity\) => \{\s*if \(!listeningTo\(\)\) return;\s*if \(take\.on\) \{\s*takeKey\(/);
  // The first beat is when the click is heard, not when it is sent.
  assert.ok(grab("startTake").includes("+ outputLag()) * 1000"));
  // Stopping writes it, the way Esc stops playing.
  assert.match(src, /case "stop":[\s\S]*?if \(take\.on\) \{\s*await finishTake\(\);/);
  // Keys still down when it stops end there.
  assert.ok(grab("finishTake").includes("for (const [key, on] of take.held) take.notes.push({ key, on, off: now });"));
});

test("the entry, the bar and their words are on the page, in French too", () => {
  assert.match(html, /data-action="record-take"><span>Record in time…<\/span>/);
  assert.match(html, /<div id="takebar" hidden>[\s\S]*?id="take-where"[\s\S]*?id="take-stop"/);
  for (const s of ["Record in time…", "Count-in", "Stop and write",
    "Recorded {notes} notes into {bars} bars — Undo takes it back"]) {
    assert.ok(i18n.includes(`"${s}":`), `${s} has no French`);
  }
});
