/*
 * instrumentkey_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Staff ▸ Instrument key…: the key a staff's instrument is in, set by
 * itself, for the instruments the list does not have in that key.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";

const src = readFileSync(new URL("./app.js", import.meta.url), "utf8");
const html = readFileSync(new URL("./index.html", import.meta.url), "utf8");
const i18n = readFileSync(new URL("./i18n.js", import.meta.url), "utf8");

// The pieces that work a key out, lifted from app.js with the dictionary
// they say their answers through.
function piece(start) {
  const at = src.indexOf(start);
  assert.ok(at >= 0, `app.js has no ${start}`);
  const rest = src.slice(at);
  const end = start.startsWith("const") ? rest.indexOf("\n];") + 3
                                        : rest.indexOf("\n}\n") + 2;
  return rest.slice(0, end);
}
const load = (lang) => new Function(i18n + `
  setLanguage("${lang}", { languages: [] });
  ${piece("const INSTRUMENT_KEYS = [")}
  ${piece("const INSTRUMENT_OCTAVES = [")}
  ${piece("function heardIn(")}
  ${piece("function instrumentKeyOf(")}
  ${piece("function intervalSaid(")}
  return { INSTRUMENT_KEYS, INSTRUMENT_OCTAVES, heardIn, instrumentKeyOf,
           intervalSaid };`)();

const en = load("en");
const key = (name) => en.INSTRUMENT_KEYS.find((k) => k.name === name);
const said = (k, down, m = en) => {
  const h = m.heardIn(m.INSTRUMENT_KEYS.find((x) => x.name === k), down);
  return [h.name, m.intervalSaid(h.steps, h.semis)];
};

test("a key and an octave are the note a written C sounds as", () => {
  assert.deepEqual(said("C", 0), ["C4", "as written"]);
  assert.deepEqual(said("Bb", 0), ["Bb3", "a major second lower"]);   // trumpet
  assert.deepEqual(said("Bb", 1), ["Bb2", "a major ninth lower"]);    // euphonium
  assert.deepEqual(said("Bb", 2),
    ["Bb1", "two octaves and a major second lower"]);                // sousaphone
  assert.deepEqual(said("Eb", 0), ["Eb3", "a major sixth lower"]);    // alto sax
  assert.deepEqual(said("Eb", 1),
    ["Eb2", "an octave and a major sixth lower"]);                   // baritone sax
  assert.deepEqual(said("Eb", -1), ["Eb4", "a minor third higher"]);  // E flat clarinet
  assert.deepEqual(said("F", 0), ["F3", "a perfect fifth lower"]);    // horn
  assert.deepEqual(said("A", 0), ["A3", "a minor third lower"]);
  assert.deepEqual(said("G", 0), ["G3", "a perfect fourth lower"]);   // alto flute
  assert.deepEqual(said("D", -1), ["D4", "a major second higher"]);   // trumpet in D
  assert.deepEqual(said("C", 1), ["C3", "an octave lower"]);          // guitar
  assert.deepEqual(said("C", -1), ["C5", "an octave higher"]);        // piccolo
  assert.deepEqual(said("C", -2), ["C6", "two octaves higher"]);      // glockenspiel
  // F sharp is a fifth below C by the letters and a semitone short of one.
  assert.deepEqual(said("F#", 0), ["F#3", "a diminished fifth lower"]);
  assert.deepEqual(said("F#", -1), ["F#4", "an augmented fourth higher"]);
});

test("a staff's transposition opens the dialog on its own key", () => {
  // Every answer the dialog can give, sent and read back.
  for (let k = 0; k < en.INSTRUMENT_KEYS.length; k++) {
    for (const down of en.INSTRUMENT_OCTAVES) {
      const h = en.heardIn(en.INSTRUMENT_KEYS[k], down);
      assert.deepEqual(en.instrumentKeyOf(h.semis), { key: k, down },
        `${h.name} is ${h.semis} semitones`);
    }
  }
  assert.deepEqual(en.instrumentKeyOf(0), { key: 0, down: 0 });
  assert.equal(en.INSTRUMENT_KEYS[en.instrumentKeyOf(-14).key].name, "Bb");
  assert.equal(key("Bb").shown, "in B♭");
});

test("it is said in French", () => {
  const fr = load("fr");
  assert.deepEqual(said("Bb", 1, fr), ["Bb2", "une neuvième majeure plus bas"]);
  assert.deepEqual(said("Bb", 2, fr),
    ["Bb1", "deux octaves et une seconde majeure plus bas"]);
  assert.deepEqual(said("C", 0, fr), ["C4", "comme écrit"]);
  // Every piece any answer is made of has its French.
  for (const k of fr.INSTRUMENT_KEYS) {
    assert.ok(i18n.includes(`"${k.shown}":`), `${k.shown} has no French`);
    for (const down of fr.INSTRUMENT_OCTAVES) {
      const h = fr.heardIn(k, down);
      const english = en.intervalSaid(h.steps, h.semis);
      const french = fr.intervalSaid(h.steps, h.semis);
      assert.doesNotMatch(french, /\b(an?|and|lower|higher|written|minor|major|perfect|second|third)\b/,
        `${h.name}: "${english}" came out as "${french}"`);
    }
  }
  for (const s of ["Instrument key…", "Instrument key", "The instrument is",
                   "and sounds"]) {
    assert.ok(i18n.includes(`"${s}":`), `${s} has no French`);
  }
});

test("the entry is on the Staff menu and asks the staff for the key", () => {
  assert.match(html,
    /data-action="set-instrument"[\s\S]{0,80}data-action="instrument-key"/);
  assert.match(html, /<dialog id="instkey">[\s\S]*id="instkey-note"[\s\S]*id="instkey-octave"/);
  assert.match(src, /case "instrument-key": await instrumentKeyDialog\(\); break;/);
  const fn = piece("async function instrumentKeyDialog(");
  assert.match(fn, /\/api\/staff\?part=\$\{part\}&transposition=\$\{encodeURIComponent\(heard\.name\)\}/);
  // A drum staff is in no key, and is told so before it is asked.
  assert.match(fn, /staff\.clef === "percussion"/);
});
