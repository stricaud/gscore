/*
 * mictake_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Recording in time through the microphone: the take is kept whole and read
 * by the core when it stops, its notes timed from the first beat as heard
 * less the microphone's own delay — which is measured by clapping on the
 * click — and the click itself left out where the microphone heard it.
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
const { micNotes, micLagOf } = new Function(
  grab("micNotes") + "\n" + grab("micLagOf") + "\nreturn { micNotes, micLagOf };")();

test("notes read off a recording are timed from the first beat, less the microphone's delay", () => {
  // The recording began at 10 s on the audio clock; the first beat was
  // heard at 12 s; the microphone hears 50 ms late.
  const heard = { firstAt: 10 };
  const got = micNotes(heard, [
    { key: 72, on: 2.05, off: 2.5 },   // on the first beat
    { key: 74, on: 2.56, off: 3.0 },   // the second, a hair late
  ], 12, 0.05, 0.5, 4);
  assert.deepEqual(got.map((n) => [n.key, +n.on.toFixed(3), +n.off.toFixed(3)]),
    [[72, 0, 0.45], [74, 0.51, 0.95]]);
});

test("the click is left out where the microphone heard it, and nothing long before the take", () => {
  const heard = { firstAt: 0 };
  const got = micNotes(heard, [
    { key: 96, on: 0.5, off: 0.55 },  // a click of the count-in, heard
    { key: 96, on: 2.0, off: 2.06 },  // a click on the first beat
    { key: 72, on: 2.0, off: 2.45 },  // a note on it, which stays
    { key: 60, on: 0.2, off: 0.6 },   // a cough in the count-in
    { key: 71, on: 2.75, off: 2.8 },  // short and off the click: a note
  ], 2, 0, 0.5, 4);
  assert.deepEqual(got.map((n) => n.key), [72, 71]);
});

test("the delay is the middle of how far the claps were from their clicks", () => {
  const clicks = [1, 2, 3, 4, 5, 6, 7, 8];
  // Claps 60 ms late, one missed, one wild, one 300 ms out (not counted).
  const claps = [1.06, 2.06, 3.07, 4.05, 5.06, 6.2, 7.06, 8.36];
  assert.equal(+micLagOf(claps, clicks).toFixed(3), 0.06);
  // Too few claps heard to say.
  assert.equal(micLagOf([1.06, 2.06, 3.06], clicks), null);
});

test("a take through the microphone measures the delay first, and is read when it stops", () => {
  const start = grab("startTake");
  assert.match(start, /if \(!state\.micMeasured && !\(await micTiming\(\)\)\) return;/);
  assert.ok(start.includes('capture: source === "mic" ? micCapture() : null'));
  const finish = grab("finishTake");
  assert.ok(finish.includes('await listenTo(heard, "notes")'));
  assert.ok(finish.includes("(Number(state.micLag) || 0) / 1000"));
  // A keyboard does not add to a take through the microphone.
  assert.ok(grab("takeKey").includes('if (take.source && take.source !== "midi") return;'));
  // The measurement and a take do not run at once.
  assert.ok(grab("micTiming").includes("if (micTimingOn || take.on) return false;"));
  assert.ok(start.includes("if (micTimingOn) return;"));
});

test("the entries are on the page, in French too", () => {
  assert.ok(grab("playInDialog").includes('await startTake("mic");'));
  assert.match(html, /<dialog id="playin">[\s\S]*?id="playin-timing"/);
  for (const s of ["Microphone timing", "Clap",
    "The microphone hears {ms} ms late; that is taken off every note recorded through it"]) {
    assert.ok(i18n.includes(`"${s}":`), `${s} has no French`);
  }
});
