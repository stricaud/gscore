/*
 * makefont_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Playback sound… offers an instrument of one's own: recorded a note at a
 * time and made into a soundfont. The reading and the making are the
 * core's; this is the page's half — what is sent, what the list says, and
 * that the way in is where it was asked for.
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
const { takesBody, takeKept, takeSaid, takesClef, takeStaff, makeRequest } = new Function("t",
  ["takesBody", "takeKept", "takeSaid", "takesClef", "takeStaff", "makeRequest"].map(grab).join("\n") +
  "\nreturn { takesBody, takeKept, takeSaid, takesClef, takeStaff, makeRequest };")((s) => s);

test("the recordings are sent one after another, each with its rate and its length", () => {
  const body = takesBody([
    { rate: 44100, samples: Int16Array.from([1, -2, 3]) },
    { rate: 48000, samples: Int16Array.from([-32768, 32767]) },
  ]);
  const v = new DataView(body);
  assert.equal(body.byteLength, 8 + 6 + 8 + 4);
  assert.equal(v.getUint32(0, true), 44100);
  assert.equal(v.getUint32(4, true), 3);
  assert.deepEqual([v.getInt16(8, true), v.getInt16(10, true), v.getInt16(12, true)], [1, -2, 3]);
  assert.equal(v.getUint32(14, true), 48000);
  assert.equal(v.getUint32(18, true), 2);
  assert.deepEqual([v.getInt16(22, true), v.getInt16(24, true)], [-32768, 32767]);
  assert.equal(takesBody([]).byteLength, 0);
});

test("the notes are listed lowest first, and one played again replaces the first go at it", () => {
  const take = (key, tag) => ({ info: { key }, tag });
  let taken = [];
  taken = takeKept(taken, take(69, "a"));
  taken = takeKept(taken, take(60, "c"));
  taken = takeKept(taken, take(72, "c2"));
  assert.deepEqual(taken.map((tk) => tk.info.key), [60, 69, 72]);
  taken = takeKept(taken, take(69, "again"));
  assert.deepEqual(taken.map((tk) => tk.tag), ["c", "again", "c2"]);
});

test("each recording says how long it is and what is wrong with it", () => {
  const good = takeSaid({ seconds: 1.84, loopStart: 100, loopEnd: 900 });
  assert.equal(good.warn, false);
  assert.match(good.text, /^1\.8 s — holds/);
  const short = takeSaid({ seconds: 0.4, loopStart: 0, loopEnd: 0 });
  assert.equal(short.warn, false);
  assert.match(short.text, /no steady stretch/);
  // Too quiet or too loud is the thing to say, whatever else is true.
  assert.equal(takeSaid({ seconds: 2, quiet: true, loopStart: 1, loopEnd: 9 }).warn, true);
  assert.match(takeSaid({ seconds: 2, loud: true }).text, /move back/);
});

test("a recorded note is drawn where it is written, in the clef the instrument sits in", () => {
  // A flute is in the treble clef and a cello in the bass, by the note in
  // the middle of what was recorded and not by its extremes.
  assert.equal(takesClef([]), "treble");
  assert.equal(takesClef([67, 72, 79, 84]), "treble");
  assert.equal(takesClef([36, 43, 50, 57, 64]), "bass");
  assert.equal(takesClef([60]), "treble");
  assert.equal(takesClef([59]), "bass");

  const glyphs = (spec) => spec.g.map(([ch, , step]) => [ch.codePointAt(0).toString(16), step]);
  // A4: the second space of the treble staff, no sharp, no ledger lines.
  const a4 = takeStaff(69, "treble");
  assert.deepEqual(glyphs(a4), [["e050", -2], ["e0a2", -1]]);
  assert.deepEqual(a4.l, []);
  // Middle C hangs on one ledger line under the treble staff and sits on
  // one over the bass staff.
  assert.deepEqual(takeStaff(60, "treble").l.map((l) => l[1]), [-6]);
  assert.deepEqual(takeStaff(60, "bass").l.map((l) => l[1]), [6]);
  // F sharp below it: the fourth line of the bass staff, with its sharp
  // on the same line and before the note.
  const fs3 = takeStaff(54, "bass");
  assert.deepEqual(glyphs(fs3), [["e062", 2], ["e0a2", 2], ["e262", 2]]);
  assert.ok(fs3.g[2][1] < fs3.g[1][1], "the sharp is after the note");
  // A piccolo's top C is five ledger lines up, and the picture grows to
  // hold it: nothing is drawn outside its own box.
  const c7 = takeStaff(96, "treble");
  assert.deepEqual(c7.l.map((l) => l[1]), [6, 8, 10, 12, 14]);
  assert.ok(c7.h / 2 - c7.step / 2 >= 1, "the note is off the top of its picture");
  const low = takeStaff(28, "bass");
  assert.ok(low.h / 2 - low.step / 2 <= low.h - 1, "the note is off the bottom of its picture");

  // And the list draws them with the same routine the engraving window uses.
  const dlg = grab("makeSoundfontDialog");
  assert.ok(dlg.includes("knobPicture(takeStaff(tk.info.key, clef))"));
});

test("Playback sound… leads to it", () => {
  const sound = grab("playbackSound");
  assert.ok(sound.includes('{ value: "make", label: "Record your own instrument…", now: true }'),
    "the entry is not in the list");
  assert.match(sound, /if \(choice === "make"\) \{\s*await makeSoundfontDialog\(\);/);
});

test("the window is on the page, in French too", () => {
  assert.match(html, /<dialog id="makefont">[\s\S]*?id="makefont-name"[\s\S]*?id="makefont-rec"[\s\S]*?id="makefont-list"[\s\S]*?id="makefont-make"[^>]*disabled[\s\S]*?<\/dialog>/);
  for (const s of ["Record your own instrument", "Record a note", "Create the soundfont",
    "My instrument", "{note} recorded. Play the next one."]) {
    assert.ok(i18n.includes(`"${s}":`), `${s} has no French`);
  }
});

test("an opened instrument goes back where it came from, and anything else is asked about", () => {
  const fresh = (key) => ({ info: { key }, samples: new Int16Array(4), rate: 44100 });
  const kept = (key) => ({ info: { key }, from: "/fonts/Band.sf2", of: "Flute" });
  const said = (p) => Object.fromEntries(p);

  // A new instrument: nothing carried over, and a name that is taken is
  // asked about before anything is written.
  assert.deepEqual(said(makeRequest("Oboe", [fresh(69)], null, false, "")),
    { name: "Oboe", exists: "ask" });
  // Which instrument it is goes with it, where that has been said.
  assert.equal(makeRequest("Oboe", [fresh(69)], null, false, "wind.reed.oboe").get("sound"), "wind.reed.oboe");
  // One opened out of a soundfont of several, a note played again and one
  // added, saved under its own name: the notes not touched are carried
  // over by their keys, and it goes back into that soundfont, in its place.
  const opened = { font: "/fonts/Band.sf2", name: "Flute" };
  assert.deepEqual(said(makeRequest("Flute", [kept(67), fresh(69), kept(72)], opened, false, "wind.flutes.flute")),
    { name: "Flute", sound: "wind.flutes.flute", from: "/fonts/Band.sf2", instrument: "Flute",
      keep: "67,72", into: "/fonts/Band.sf2" });
  // The same under another name is another instrument, in a soundfont of
  // its own, and is asked about like any other.
  const copy = makeRequest("Piccolo", [kept(67)], opened, false, "");
  assert.equal(copy.get("exists"), "ask");
  assert.equal(copy.has("into"), false);
  // In a page there is the one, and no folder to clash in.
  assert.deepEqual(said(makeRequest("Mine", [fresh(60)], null, true, "")), { name: "Mine", as: "file" });

  // Only what was just played is sent; what is kept is already in the file.
  assert.equal(takesBody([kept(67), fresh(69), kept(72)].filter((tk) => tk.samples)).byteLength, 8 + 8);

  // The question about a name that is taken offers keeping both first, and
  // is the one question for a new instrument and for a combination.
  const there = grab("askSoundfontThere");
  assert.match(there, /value: "number"[\s\S]*?\{ value: "number"[\s\S]*?\{ value: "replace"/);
  const dlg = grab("makeSoundfontDialog");
  assert.equal(dlg.split("await askSoundfontThere(await res.json())").length, 3,
    "a name that is taken is not asked about in both places");
  assert.ok(dlg.includes('p.set("exists", what)'));
});

test("the instruments already recorded are listed, and a note can be heard and played again", () => {
  assert.match(html, /<dialog id="makefont">[\s\S]*?id="makefont-have" hidden[\s\S]*?id="makefont-have-list"[\s\S]*?<\/dialog>/);
  const dlg = grab("makeSoundfontDialog");
  assert.ok(dlg.includes('fetch("/api/soundfont/made")'), "what is already recorded is not asked for");
  assert.ok(dlg.includes('button(t("Listen"), () => play(tk))'));
  assert.ok(dlg.includes('button(t("Record again"), () => start(tk.info.key))'));
  // Asked for one note and given another, nothing is changed.
  assert.ok(dlg.includes("wanted !== null && info.key !== wanted"));
  // Another instrument is not opened over notes that are saved nowhere.
  assert.match(dlg, /const open = async \(inst\) => \{\s*if \(busy \|\| rec\) return;\s*if \(unsaved\(\)\) \{/);
  // One inside a soundfont of several is asked for by its name there.
  assert.ok(dlg.includes("new URLSearchParams({ font: inst.font, instrument: inst.name })"));
  for (const s of ["Listen", "Record again", "Save the changes", "Keep both, and number the new one",
    "Replace it"]) {
    assert.ok(i18n.includes(`"${s}":`), `${s} has no French`);
  }
});

test("instruments are ticked and combined into one soundfont, each saying which instrument it is", () => {
  assert.match(html, /<dialog id="makefont">[\s\S]*?id="makefont-is"[\s\S]*?id="makefont-combine" disabled[\s\S]*?<\/dialog>/);
  const dlg = grab("makeSoundfontDialog");
  // Two or more, and nothing unsaved thrown away by it.
  assert.ok(dlg.includes("combineBtn.disabled = busy || !!rec || ticked.size < 2"));
  assert.match(dlg, /combineBtn\.onclick = async \(\) => \{\s*if \(busy \|\| rec \|\| ticked\.size < 2\) return;\s*if \(unsaved\(\)\) \{/);
  assert.ok(dlg.includes('fetch("/api/soundfont/combine?" + p.toString()'));
  assert.ok(dlg.includes('new URLSearchParams({ name: called.trim() || t("My instruments"), exists: "ask" })'),
    "a combination is written over a soundfont without asking");
  // Which instrument it is comes from the list a staff's is chosen from,
  // without the drums: a kit is not played by pitch.
  assert.match(dlg, /isBtn\.onclick = async[\s\S]*?await instrumentOptions\(\);[\s\S]*?if \(x\.percussion \|\| seen\.has\(x\.sound\)\) continue;/);
  for (const s of ["Combine the ticked ones into one soundfont…", "Which instrument it is",
    "Not said. Choose…", "My instruments", "in {soundfont}"]) {
    assert.ok(i18n.includes(`"${s}":`), `${s} has no French`);
  }
});

test("the microphone is let go when the window closes, and nothing is made without a note", () => {
  const dlg = grab("makeSoundfontDialog");
  assert.ok(dlg.includes("closeMicrophone();"), "the microphone is left open");
  assert.ok(dlg.includes("makeBtn.disabled = busy || !!rec || !taken.length"),
    "a soundfont of nothing can be asked for");
  assert.ok(dlg.includes("stopTakePlaying();"), "a note is left playing");
});
