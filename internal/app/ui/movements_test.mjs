/*
 * movements_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A work in several movements opens one movement to a tab. The core does
 * the opening; the page asks for it where it has tabs, names each tab for
 * its movement, and has the tab strip find the others.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const src = appSource();
const tabs = readFileSync(new URL("./tabs.js", import.meta.url), "utf8");

const grab = (name) => {
  const m = src.match(new RegExp("^(?:async )?function " + name + "\\([\\s\\S]*?^}", "m"));
  if (!m) throw new Error("the editor has no " + name);
  return m[0];
};
const make = (tabsHost) => new Function("tabsHost",
  ["documentName", "documentLabel", "movementTabs", "tellMovements"].map(grab).join("\n") +
  "\nlet movementsOpened = '';\nreturn { documentName, documentLabel, movementTabs, tellMovements };")(tabsHost);

test("a movement is called for its file and itself, and its tab for itself alone", () => {
  const { documentName, documentLabel } = make(null);
  const kyrie = { filename: "/music/Requiem.dorico", movement: "Kyrie", unsaved: false };
  assert.equal(documentName(kyrie), "/music/Requiem.dorico — Kyrie");
  assert.equal(documentLabel(kyrie), "Kyrie");
  assert.equal(documentLabel({ ...kyrie, unsaved: true }), "Kyrie *");
  // Any other score is what it always was, and its tab is named by the
  // strip from its file.
  const plain = { filename: "/music/jig.abc", unsaved: true };
  assert.equal(documentName(plain), "/music/jig.abc *");
  assert.equal(documentLabel(plain), "");
  assert.equal(documentName({ unsaved: false }), "untitled");
});

test("movements are asked for in tabs only where there are tabs", () => {
  assert.equal(make(null).movementTabs(), "");
  assert.equal(make({ title() {} }).movementTabs(), "", "a strip that cannot look for them was asked to");
  assert.equal(make({ sync() {} }).movementTabs(), "&tabs=1");
  // Every way a file is opened asks.
  for (const call of ['"/api/open?name=" + encodeURIComponent(file.name) + reader + movementTabs()',
    '"/api/openpath?path=" + encodeURIComponent(path) + reader + movementTabs()',
    '"/api/openpath?path=" + encodeURIComponent(path) + movementTabs()']) {
    assert.ok(src.includes(call), `${call} is not how it is opened`);
  }
});

test("the tab strip is told once to find a work's other movements", () => {
  let looked = 0;
  const { tellMovements } = make({ sync() { looked++; } });
  tellMovements({ filename: "/music/jig.abc" });
  assert.equal(looked, 0, "a score that is no movement sent the strip looking");
  const kyrie = { filename: "/music/Requiem.dorico", movement: "Kyrie" };
  tellMovements(kyrie);
  tellMovements(kyrie);
  assert.equal(looked, 1, "the strip is sent looking every time the score is read");
  tellMovements({ filename: "/music/Mass.dorico", movement: "Gloria" });
  assert.equal(looked, 2, "another work opened in the same tab was not looked for");
  // Where it is told: with the title, every time the score's own facts are read.
  assert.match(src, /tellNativeTitle\(documentName\(i\), documentLabel\(i\)\);\s*tellMovements\(i\);/);
});

test("the strip names a tab by its movement and brings closed ones back with their file", () => {
  assert.match(tabs, /title\(win, name, label\) \{[\s\S]*?tab\.label\.textContent = label \|\| baseName\(name\) \|\| "untitled";/);
  assert.match(tabs, /\n    sync\(\) \{\s*return sync\(\);\s*\},/);
  // A score whose tab was closed is not given a tab again by a look at
  // what was open that began before it was.
  assert.match(tabs, /if \(tab\.token !== "default"\) closed\.add\(tab\.token\);\s*try \{\s*await fetch\("\/api\/session\?close="/);
  assert.ok(tabs.includes("if (closed.has(s.session)) continue;"));
  // A file one of whose movements is open: the others are asked back
  // before that one is shown, and nothing is opened over it.
  assert.match(tabs, /if \(open\.movement\) \{[\s\S]*?"\/api\/session\?movements=1&path=" \+ encodeURIComponent\(path\)[\s\S]*?await sync\(\);\s*\}/);
});
