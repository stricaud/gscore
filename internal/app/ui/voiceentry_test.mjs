/*
 * voiceentry_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Singing, whistling or playing the notes in. A note is written once it
 * has been held steady, and not again until the voice stops or moves: a
 * scale sung legato is a scale, a note sung twice with a breath between is
 * two notes, and one long note is one note.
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
const { voiceStep, voiceName, voiceLevel } = new Function(
  "const voiceSteady = 3;\n" + ["voiceStep", "voiceName", "voiceLevel"].map(grab).join("\n") +
  "\nreturn { voiceStep, voiceName, voiceLevel };")();

// What a run of readings writes: a key, or null for nothing heard.
function sung(...readings) {
  const heard = { key: null, run: 0, written: null };
  return readings.map((k) => voiceStep(heard, k)).filter((k) => k !== null);
}

test("a note held steady is written once, however long it is held", () => {
  assert.deepEqual(sung(69, 69, 69, 69, 69, 69, 69, 69), [69]);
  // Not held long enough: a scoop into a note, a blip.
  assert.deepEqual(sung(69, 69, null, 70, null), []);
});

test("a voice moving from note to note writes each, a breath between two the same writes both", () => {
  assert.deepEqual(sung(60, 60, 60, 62, 62, 62, 64, 64, 64), [60, 62, 64]);
  assert.deepEqual(sung(62, 62, 62, 62, null, 62, 62, 62), [62, 62]);
  // Moving away and back without a break is a change of note both times.
  assert.deepEqual(sung(62, 62, 62, 64, 64, 64, 62, 62, 62), [62, 64, 62]);
  // A wobble across the line between two keys is not a note of its own.
  assert.deepEqual(sung(62, 62, 62, 63, 62, 62, 63, 62, 62), [62]);
});

test("what is heard is named and measured as a musician would", () => {
  assert.equal(voiceName(69), "A4");
  assert.equal(voiceName(61), "C♯4");
  assert.equal(voiceName(96), "C7");
  assert.equal(voiceLevel(new Float32Array(100)), 0);
  assert.ok(Math.abs(voiceLevel(Float32Array.from({ length: 100 }, () => 0.5)) - 0.5) < 1e-6);
});

test("it writes through the door a MIDI key does, and never as a chord", () => {
  const once = grab("listenOnce");
  assert.ok(once.includes("playedNote(write, false);"));
  // The octave setting moves what is heard before anything is decided.
  assert.ok(once.includes("key + 12 * voiceIn.shift"));
  // The pitch is the core's, as a recorded note's is.
  assert.ok(once.includes('fetch("/api/pitch?rate="'));
  // A note written is not played back into the microphone listening to it.
  assert.match(grab("soundAsWritten"), /if \(typeof voiceIn !== "undefined" && voiceIn\.on\) return;/);
  // Stopping lets the microphone go.
  assert.ok(grab("stopVoice").includes("closeMicrophone();"));
});

test("the entry, the bar and its words are on the page, in French too", () => {
  // Reached through Play ▸ Play notes in…, by choosing the microphone and
  // one note at a time: see playin_test.
  assert.ok(grab("playInDialog").includes("await startVoice();"));
  assert.match(html, /<div id="voicebar" hidden>[\s\S]*?id="voice-heard"[\s\S]*?<select id="voice-shift">[\s\S]*?value="-2">two octaves lower[\s\S]*?id="voice-stop"/);
  for (const s of ["Write it", "an octave lower", "two octaves lower",
    "Stop listening", "The length is the toolbar's."]) {
    assert.ok(i18n.includes(`"${s}":`), `${s} has no French`);
  }
});
