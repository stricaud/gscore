/*
 * videopiano_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * File ▸ Export ▸ Video… asks whether the film has the piano along the
 * bottom, which a film of a band has no use for.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";

const src = readFileSync(new URL("./app.js", import.meta.url), "utf8");
const html = readFileSync(new URL("./index.html", import.meta.url), "utf8");
const i18n = readFileSync(new URL("./i18n.js", import.meta.url), "utf8");

const at = src.indexOf("async function exportVideo(");
const fn = src.slice(at, src.indexOf("\n}\n", at) + 2);

const grab = (name) => {
  const m = src.match(new RegExp("^function " + name + "\\([\\s\\S]*?^}", "m"));
  if (!m) throw new Error("app.js has no " + name);
  return m[0];
};
const { staffTitle, filmInstruments, filmStaves } = new Function("t",
  grab("staffTitle") + "\n" + grab("filmInstruments") + "\n" + grab("filmStaves") +
  "\nreturn { staffTitle, filmInstruments, filmStaves };")((s) => s);

// A band with a piano in it: the piano's two staves are joined by a brace,
// and the tuba has been put away with the eye beside its name.
const band = {
  parts: [
    { name: "Flute" }, { name: "Trumpet" }, { name: "Trumpet" },
    { name: "Tuba", hidden: true }, { name: "Piano" }, { name: "Voice P1" }, { name: "" },
  ],
  groups: [
    { first: 0, last: 3, symbol: "bracket" },
    { first: 4, last: 5, symbol: "brace", name: "Piano" },
  ],
};

// exportVideo, run against a page that is only what it touches.
async function run({ kept, tick, press, info, untick }) {
  const store = new Map(kept === undefined ? [] : [["videoPiano", kept]]);
  const box = { checked: false };
  const asked = [];
  const dlg = {
    returnValue: "", listeners: [],
    addEventListener(_, f) { this.listeners.push(f); },
    removeEventListener(_, f) { this.listeners = this.listeners.filter((g) => g !== f); },
    showModal() {
      // Whoever is at the window: sees the box as it opens, changes it or
      // not, and presses a button.
      queueMicrotask(() => {
        asked.push({ opened: box.checked });
        if (tick !== undefined) box.checked = tick;
        this.returnValue = press;
        for (const f of [...this.listeners]) f();
      });
    },
  };
  const page = { "#video": dlg, "#video-piano": box, "#busy-text": null };
  const saved = [];
  // The instruments, as boxes that are only whether they are ticked.
  const offer = (list) => {
    const ticked = list.map((inst) => inst.shown);
    for (const i of untick || []) ticked[i] = false;
    return () => filmStaves(list, ticked);
  };
  const exportVideo = new Function(
    "state", "filmInstruments", "offerFilmInstruments",
    "$", "fetch", "status", "t", "rememberedRecordFont", "saveRequest",
    "remembered", "remember", "setInterval", "clearInterval",
    `${fn}; return exportVideo;`)(
    { info: info || { parts: [{ name: "Flute" }] } }, filmInstruments, offer,
    (sel) => page[sel],
    async () => ({ json: async () => ({ missing: [], install: "" }) }),
    () => {}, (s) => s, async () => "/fonts/one.sf2",
    async (query) => {
      saved.push(new URLSearchParams(query));
      return { ok: true, json: async () => ({ path: "/tmp/film.mp4" }) };
    },
    (k) => (store.has(k) ? store.get(k) : null), (k, v) => store.set(k, v),
    () => 0, () => {});
  await exportVideo();
  return { saved, asked, kept: store.get("videoPiano") };
}

test("the film has its piano unless the box is unticked", async () => {
  const first = await run({ press: "ok" });
  assert.equal(first.asked[0].opened, true, "the box opens ticked");
  assert.equal(first.saved.length, 1);
  assert.equal(first.saved[0].get("as"), "mp4");
  assert.equal(first.saved[0].get("font"), "/fonts/one.sf2");
  assert.equal(first.saved[0].has("piano"), false);

  const without = await run({ press: "ok", tick: false });
  assert.equal(without.saved[0].get("piano"), "0");
  assert.equal(without.kept, "0");
});

test("the answer is kept for the next film, and can be changed back", async () => {
  const next = await run({ kept: "0", press: "ok" });
  assert.equal(next.asked[0].opened, false, "the box opens as it was left");
  assert.equal(next.saved[0].get("piano"), "0");

  const back = await run({ kept: "0", press: "ok", tick: true });
  assert.equal(back.saved[0].has("piano"), false);
  assert.equal(back.kept, "1");
});

test("Cancel makes no film and keeps nothing", async () => {
  const no = await run({ kept: "1", press: "cancel", tick: false });
  assert.equal(no.saved.length, 0);
  assert.equal(no.kept, "1");
});

test("the question is on the page, in French too", () => {
  assert.match(html,
    /<dialog id="video">[\s\S]*?<input type="checkbox" id="video-piano" checked>[\s\S]*?<\/dialog>/);
  for (const s of ["Export as video", "Show a piano under the music"]) {
    assert.ok(html.includes(s), `${s} is not on the page`);
    assert.ok(i18n.includes(`"${s}":`), `${s} has no French`);
  }
  // What is kept is kept where a private window does not throw.
  assert.match(src, /function remembered\(key\) \{\s*try \{ return localStorage\.getItem\(key\)/);
});

test("a piano's two staves are its right hand and its left, whatever the file called them", () => {
  assert.equal(staffTitle(band, 4), "Piano right hand");
  assert.equal(staffTitle(band, 5), "Piano left hand");
  // Everything else goes by its own name, and a staff with none by its number.
  assert.equal(staffTitle(band, 0), "Flute");
  assert.equal(staffTitle(band, 2), "Trumpet");
  assert.equal(staffTitle(band, 6), "Staff 7");
  // Under a brace with no name of its own the staves go by theirs, which
  // is usually what they are already: "right" must not be "right right hand".
  const unnamed = { parts: [{ name: "right" }, { name: "left" }], groups: [{ first: 0, last: 1, symbol: "brace" }] };
  assert.equal(staffTitle(unnamed, 0), "right");
  assert.equal(staffTitle(unnamed, 1), "left");
  // Three staves under one brace are not two hands, and a bracket is a
  // section of the band and not an instrument.
  const organ = { parts: [{ name: "Great" }, { name: "Swell" }, { name: "Pedal" }],
    groups: [{ first: 0, last: 2, symbol: "brace", name: "Organ" }] };
  assert.equal(staffTitle(organ, 0), "Great");
  assert.equal(staffTitle(band, 1), "Trumpet");
  // The cards beside the score say the same.
  assert.ok(src.includes(">${escapeHTML(staffTitle(i, idx))}</button>"),
    "the staff cards still say Piano over Voice P1");
});

test("every staff of a score is listed, a piano's hands apart", () => {
  const list = filmInstruments(band);
  assert.deepEqual(list.map((i) => [i.name, i.staves, i.shown]), [
    ["Flute", [0], true], ["Trumpet", [1], true], ["Trumpet", [2], true],
    ["Tuba", [3], false], ["Piano right hand", [4], true], ["Piano left hand", [5], true],
    ["Staff 7", [6], true],
  ]);
  assert.deepEqual(filmInstruments(null), []);
  assert.deepEqual(filmInstruments({ parts: [{ name: "Flute" }] }).map((i) => i.staves), [[0]]);
});

test("a film is of the instruments ticked, and of the score as it stands when nothing was changed", async () => {
  // Nothing changed: the film is asked for as it always was.
  const asItIs = await run({ press: "ok", info: band });
  assert.equal(asItIs.saved[0].has("staves"), false);

  // The second trumpet and the piano's left hand unticked.
  const some = await run({ press: "ok", info: band, untick: [2, 5] });
  assert.equal(some.saved[0].get("staves"), "0,1,4,6");
  // Both hands: the piano is out of the film.
  const noPiano = await run({ press: "ok", info: band, untick: [4, 5] });
  assert.equal(noPiano.saved[0].get("staves"), "0,1,2,6");

  // Ticked or not, as a list.
  const list = filmInstruments(band);
  assert.deepEqual(filmStaves(list, list.map(() => true)), [0, 1, 2, 3, 4, 5, 6],
    "the tuba, put away in the score, can be had back for the film");
  assert.equal(filmStaves(list, list.map((i) => i.shown)), null);

  // One instrument: no question, and nothing said.
  const solo = await run({ press: "ok" });
  assert.equal(solo.saved[0].has("staves"), false);
});

test("the list is on the page, the button waits for one instrument, in French too", () => {
  assert.match(html, /<dialog id="video">[\s\S]*?id="video-staves"[\s\S]*?id="video-ok"[\s\S]*?<\/dialog>/);
  const offer = grab("offerFilmInstruments");
  assert.ok(offer.includes("ok.disabled = !ticks.some((c) => c.checked)"),
    "a film of nobody can be asked for");
  assert.ok(offer.includes("list.length < 2"), "one instrument is asked about");
  for (const s of ["The instruments in the video — one left out is neither seen nor heard:",
    "Staff {n}", "{name} right hand", "{name} left hand"]) {
    assert.ok(i18n.includes(`"${s}":`), `${s} has no French`);
  }
});
