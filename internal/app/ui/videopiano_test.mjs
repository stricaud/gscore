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

// exportVideo, run against a page that is only what it touches.
async function run({ kept, tick, press }) {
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
  const exportVideo = new Function(
    "$", "fetch", "status", "t", "rememberedRecordFont", "saveRequest",
    "remembered", "remember", "setInterval", "clearInterval",
    `${fn}; return exportVideo;`)(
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
