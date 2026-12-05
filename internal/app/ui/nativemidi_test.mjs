/*
 * nativemidi_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A MIDI keyboard in the Mac application.
 *
 * WebKit has no Web MIDI, so inside the application the keyboards are read
 * by the application itself (MIDI.swift) and handed to the page. The page
 * asks for the list, says which one to listen to, and is handed every key
 * pressed — which it writes exactly as a key from Web MIDI. Which keyboard
 * is listened to is the application's, so it holds for every tab, and a key
 * goes to the score in front.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const src = appSource();
const tabs = readFileSync(new URL("./tabs.js", import.meta.url), "utf8");
const swift = readFileSync(new URL("../../../ui/macosx/Sources/MIDI.swift", import.meta.url), "utf8");
const delegate = readFileSync(new URL("../../../ui/macosx/Sources/AppDelegate.swift", import.meta.url), "utf8");
const build = readFileSync(new URL("../../../ui/macosx/build.sh", import.meta.url), "utf8");

const grab = (name) => {
  const m = src.match(new RegExp("^(?:async )?function " + name + "\\([\\s\\S]*?^}", "m"));
  if (!m) throw new Error("the editor has no " + name);
  return m[0];
};

test("inside the application a keyboard can be reached without Web MIDI", () => {
  const make = (win, host, nav) => new Function("window", "tabsHost", "navigator",
    ["midiSupported", "webMidi", "nativeMidi"].map(grab).join("\n") + "\nreturn midiSupported;")(win, host, nav);
  assert.equal(make({}, null, {})(), false, "a plain WebKit window claims a keyboard");
  assert.equal(make({ gscoreNativeMidi: true }, null, {})(), true);
  assert.equal(make({}, { nativeMidi: true }, {})(), true, "a tab inside the application cannot reach one");
  assert.equal(make({}, null, { requestMIDIAccess() {} })(), true, "Chrome lost its Web MIDI");
});

test("a key pressed is written while a keyboard is listened to, and not otherwise", () => {
  const body = src.match(/window\.gscoreMidiIn = \(note, velocity\) => \{[\s\S]*?\n\};/)[0];
  const played = [];
  const run = (port) => new Function("playedNote", "listeningTo",
    body + "\nreturn window.gscoreMidiIn;".replace("window.gscoreMidiIn", "gscoreMidiIn"))
    .call(null, (n) => played.push(n), () => port);
  const window = {};
  const press = (port, note, vel) => {
    new Function("window", "playedNote", "listeningTo", "take", body)(window, (n) => played.push(n), () => port, { on: false });
    window.gscoreMidiIn(note, vel);
  };
  press("1234", 60, 90);
  press("1234", 62, 0); // a note-off sent as a note-on
  press(null, 64, 90); // nothing listened to
  assert.deepEqual(played, [60]);
  void run;
});

test("the page asks the application, through the strip of tabs, and the strip passes it on", () => {
  assert.ok(grab("nativeSources").includes('postToApplication("midi-sources")'));
  assert.ok(grab("nativeMidiDialog").includes('postToApplication("midi-listen:" + (chosen || ""))'));
  // Kept by the strip, for every tab, and every tab's menu told.
  assert.match(tabs, /if \(message\.startsWith\("midi-listen:"\)\) \{\s*midiPort = message\.slice/);
  assert.ok(tabs.includes("t.frame.contentWindow?.midiTick?.();"));
  // A key to the score in front, the list to all of them.
  assert.match(tabs, /window\.gscoreMidiIn = \(note, velocity\) => \{[\s\S]*?active\?\.frame\.contentWindow\?\.gscoreMidiIn\?\.\(note, velocity\)/);
  assert.match(tabs, /window\.gscoreMidiSources = \(list\) => \{\s*for \(const t of tabs\)/);
});

test("the application reads the keyboards and answers the page", () => {
  // The flag, set before the page draws.
  assert.ok(delegate.includes("window.gscoreNativeMidi = true;"));
  // The two messages it answers, and the two it sends.
  assert.ok(delegate.includes('case "midi-sources":'));
  assert.ok(delegate.includes('hasPrefix("midi-listen:")'));
  assert.ok(delegate.includes("window.gscoreMidiIn && window.gscoreMidiIn("));
  assert.ok(delegate.includes("window.gscoreMidiSources && window.gscoreMidiSources("));
  // A note-on with no velocity is a note-off, and running status is kept.
  // And a key let go is sent as a velocity of nothing, for playing in time.
  assert.ok(swift.includes("} else if kind == 0x80, size == 2 {"));
  assert.ok(swift.includes("status = b"));
  // And the framework is linked.
  assert.ok(build.includes("-framework CoreMIDI"));
});
