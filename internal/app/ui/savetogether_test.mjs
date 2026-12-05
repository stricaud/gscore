/*
 * savetogether_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The movements of a work: how they are opened, which is asked until
 * somebody says, and how the tabs they are in are saved together as one
 * file — the ones that belong together ticked to begin with, in their
 * order, and anything else open there to be added.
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

const togetherRows = new Function(grab("togetherRows") + "\nreturn togetherRows;")();

// What is open: the Requiem's movements out of one file, with a score that
// has nothing to do with them opened between two of them.
const open = [
  { session: "default", filename: "/m/Requiem.dorico", movement: "Requiem", title: "Requiem" },
  { session: "k", filename: "/m/Requiem.dorico", movement: "Kyrie", title: "Kyrie" },
  { session: "x", filename: "/m/jig.abc", movement: "", title: "The Kesh" },
  { session: "s", filename: "/m/Requiem.dorico", movement: "Sanctus", title: "Sanctus" },
  { session: "u", filename: "", movement: "", title: "" },
];

test("the movements of the work in front are ticked, in order, and the rest listed under them", () => {
  const rows = togetherRows(open, "k");
  assert.deepEqual(rows.map((r) => [r.name, r.on]), [
    ["Requiem", true], ["Kyrie", true], ["Sanctus", true],
    ["The Kesh", false], ["untitled", false],
  ]);
  // Each movement says which file it came out of; a score of its own says
  // nothing more than its name.
  assert.equal(rows[0].from, "Requiem.dorico");
  assert.equal(rows[3].from, "");
  assert.deepEqual(rows.map((r) => r.session), ["default", "k", "s", "x", "u"]);
});

test("from a score that is no movement, it alone is ticked", () => {
  const rows = togetherRows(open, "x");
  assert.deepEqual(rows.filter((r) => r.on).map((r) => r.name), ["The Kesh"]);
  assert.equal(rows.length, 5);
  // The empty score gscore opened on is not something to save.
  const fresh = [{ session: "default", filename: "", title: "", default: true, pristine: true }, ...open.slice(1)];
  assert.equal(togetherRows(fresh, "k").some((r) => r.session === "default"), false);
  // And movements of another file are not this one's.
  const two = [...open, { session: "g", filename: "/m/Mass.gscore", movement: "Gloria", title: "Gloria" }];
  assert.deepEqual(togetherRows(two, "g").filter((r) => r.on).map((r) => r.name), ["Gloria"]);
});

// chooseMovements, against a page that is only what it touches.
function chooser({ setting, answer }) {
  const asked = [];
  const sent = [];
  const kept = [];
  const state = { movementsOpen: setting };
  const chooseMovements = new Function("state", "askMovements", "setMovementsOpen", "fetch",
    grab("chooseMovements") + "\nreturn chooseMovements;")(
    state,
    async (n) => { asked.push(n); return answer; },
    async (how) => { kept.push(how); state.movementsOpen = how; },
    async (url) => { sent.push(url); return { ok: true }; });
  return { chooseMovements, asked, sent, kept };
}

test("how a file's movements are opened is asked until somebody says", async () => {
  // Asked, answered "in tabs", not to be remembered.
  let c = chooser({ setting: "ask", answer: { how: "tabs", keep: false } });
  assert.equal(await c.chooseMovements(14), true);
  assert.deepEqual([c.asked, c.sent, c.kept], [[14], ["/api/movements?how=tabs"], []]);

  // Asked, answered "one under another", every time from now on.
  c = chooser({ setting: "ask", answer: { how: "together", keep: true } });
  assert.equal(await c.chooseMovements(3), false);
  assert.deepEqual([c.asked, c.sent, c.kept], [[3], ["/api/movements?how=together"], ["together"]]);

  // Said already: nobody is asked.
  c = chooser({ setting: "tabs", answer: null });
  assert.equal(await c.chooseMovements(5), true);
  assert.deepEqual([c.asked, c.sent], [[], ["/api/movements?how=tabs"]]);
  c = chooser({ setting: "together", answer: null });
  assert.equal(await c.chooseMovements(5), false);
  assert.deepEqual(c.asked, []);
});

test("the question is put before the score is drawn, at every way a file is opened", () => {
  assert.equal(src.split("await settleMovements(d);\n      await reopen();").length +
    src.split("await settleMovements(d);\n    await reopen();").length - 2, 3,
    "an opening draws fourteen movements down one page before asking about them");
  // Closed without an answer, the movements stay as they were read.
  const ask = grab("askMovements");
  assert.match(ask, /if \(dlg\.returnValue !== "ok"\) \{\s*resolve\(\{ how: "together", keep: false \}\);/);
});

test("the question, the setting and the window are on the page, in French too", () => {
  assert.match(html, /<dialog id="movements-ask">[\s\S]*?name="movements-how" value="tabs" checked[\s\S]*?name="movements-how" value="together"[\s\S]*?id="movements-ask-keep"[\s\S]*?<\/dialog>/);
  // The setting is in File ▸ Settings…, with the others, and not an entry
  // of its own on a menu.
  assert.match(html, /<dialog id="settings">[\s\S]*?id="setting-movements-row" data-needs-tabs hidden>[\s\S]*?<select id="setting-movements"[\s\S]*?value="ask"[\s\S]*?value="tabs"[\s\S]*?value="together"[\s\S]*?<\/dialog>/);
  assert.equal(html.includes('data-action="movements-'), false, "it is on a menu as well");
  const settings = grab("settingsDialog");
  assert.ok(settings.includes('movements.value = now.movements || "ask"'));
  assert.ok(settings.includes('p.set("movements", movements.value);'));
  assert.ok(settings.includes("state.movementsOpen = movements.value;"));
  assert.match(html, /data-action="save-together" data-needs-tabs hidden>/);
  assert.match(html, /<dialog id="together">[\s\S]*?id="together-list"[\s\S]*?id="together-save"[\s\S]*?<\/dialog>/);
  for (const s of ["Save tabs together…", "A file of several movements opens", "Ask each time",
    "Each in a tab of its own", "One under another, in one tab", "This file holds {n} movements",
    "Do this every time, without asking", "Tick two scores or more."]) {
    assert.ok(i18n.includes(`"${s}":`), `${s} has no French`);
  }
  // Offered only where there are tabs.
  assert.ok(src.includes('$$("[data-needs-tabs]").forEach((el) => (el.hidden = !(tabsHost && tabsHost.sync)));'));
});

test("saving together is asked of the core through the one helper, and takes two scores", () => {
  const dlg = grab("saveTogetherDialog");
  assert.ok(dlg.includes('return saveRequest(p.toString(), t("Saving…"), {}, true);'));
  assert.ok(dlg.includes("saveBtn.disabled = busy || n < 2;"));
  // Each tab learns its new name afterwards.
  assert.ok(dlg.includes("tabsHost.renamed?.();"));
  const helper = grab("saveRequest");
  assert.ok(helper.includes('fetch("/api/save" + (together ? "together" : "")'));
});
