/*
 * playin_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Every way of playing notes in, from one menu entry: where from — a MIDI
 * keyboard or the microphone — and how — a note at a time, or in time with
 * the click. Five entries for one idea was a menu nobody could read.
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

test("the Play menu has one entry for playing notes in, and none of the five it replaced", () => {
  const play = html.match(/<div class="menu" data-menu="play">[\s\S]*?<\/div>\s*<\/div>/)[0];
  assert.ok(play.includes('data-action="play-in"><span>Play notes in…</span>'));
  for (const old of ["midi-input", "voice-input", "record-take", "record-take-mic", "mic-timing"]) {
    assert.equal(play.includes(`data-action="${old}"`), false, `${old} is still on the menu`);
  }
});

test("the window asks where from and how, and offers the microphone's delay", () => {
  assert.match(html, /<dialog id="playin">[\s\S]*?<select id="playin-from"[\s\S]*?name="playin-how" value="step" checked[\s\S]*?name="playin-how" value="time"[\s\S]*?id="playin-mic" hidden[\s\S]*?id="playin-shift"[\s\S]*?id="playin-timing"[\s\S]*?value="ok"[^>]*>Start[\s\S]*?<\/dialog>/);
  const dlg = grab("playInDialog");
  // Each of the four answers goes where it should.
  assert.ok(dlg.includes('await startTake("mic");'));
  assert.ok(dlg.includes("await startVoice();"));
  assert.ok(dlg.includes('await startTake("midi");'));
  assert.ok(dlg.includes("setMidiPort(id);"));
  // One source at a time.
  assert.match(dlg, /if \(chosen === "mic"\) \{\s*\/\/[^\n]*\n\s*setMidiPort\(null\);/);
  // What was chosen is offered first next time.
  assert.ok(dlg.includes('remember("playInFrom", chosen);'));
  assert.ok(dlg.includes('remember("playInHow", mode);'));
  for (const s of ["Play notes in…", "From", "One note at a time", "In time, with the click",
    "Microphone — sing, whistle or play", "Check the microphone's delay…"]) {
    assert.ok(i18n.includes(`"${s}":`), `${s} has no French`);
  }
});

test("a keyboard is listened to the same way inside the application and in a browser", () => {
  const set = grab("setMidiPort");
  assert.ok(set.includes('if (nativeMidi()) postToApplication("midi-listen:" + (id || ""));'));
  assert.ok(set.includes("else listenToMidi(id || null);"));
});
