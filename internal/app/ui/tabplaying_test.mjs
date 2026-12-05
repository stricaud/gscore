/*
 * tabplaying_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * With several scores open in tabs, the one that is playing says so on its
 * tab. The music goes on when another tab is brought to the front, and the
 * strip is where somebody looks to find which one it is coming from.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const src = appSource();
const tabs = readFileSync(new URL("./tabs.js", import.meta.url), "utf8");
const page = readFileSync(new URL("./tabs.html", import.meta.url), "utf8");

test("the editor tells the strip when it starts playing and when it stops", () => {
  // Where the play button is lit and where it is put out, and nowhere else:
  // the two cannot say different things.
  assert.match(src, /\$\("#play-btn"\)\.classList\.add\("active"\);\s*tellTabPlaying\(true\);/);
  assert.match(src, /\$\("#play-btn"\)\.classList\.remove\("active"\);\s*tellTabPlaying\(false\);/);
  assert.equal(src.split('$("#play-btn").classList.add("active")').length, 2);
  assert.equal(src.split('$("#play-btn").classList.remove("active")').length, 2);

  const m = src.match(/^function tellTabPlaying\([\s\S]*?^}/m);
  const told = [];
  const tell = new Function("tabsHost", "window", m[0] + "\nreturn tellTabPlaying;");
  tell({ playing: (w, on) => told.push(on) }, {})(true);
  tell({ playing: (w, on) => told.push(on) }, {})(false);
  assert.deepEqual(told, [true, false]);
  // In a page with no tabs, or under a strip that knows nothing of it,
  // playing is not an error.
  tell(null, {})(true);
  tell({}, {})(true);
});

test("the strip marks the tab that is playing, and no other", () => {
  assert.match(tabs, /playing\(win, on\) \{\s*const tab = tabOf\(win\);\s*if \(!tab\) return;\s*tab\.sound\.hidden = !on;\s*tab\.el\.classList\.toggle\("playing", !!on\);\s*arrows\(\);/);
  // The mark is in every tab, hidden until its score plays, in front of
  // the name.
  assert.ok(tabs.includes('sound.hidden = true;'));
  assert.ok(tabs.includes("el.append(sound, name, close);"));
  // An editor coming up in a frame is not playing, whatever was there.
  assert.match(tabs, /ready\(win\) \{[\s\S]*?tab\.sound\.hidden = true;\s*tab\.el\.classList\.remove\("playing"\);/);
  // And it is drawn, and not shrunk away beside a long name.
  assert.match(page, /\.tab \.sound \{\s*flex: none;[\s\S]*?border-left: 8px solid var\(--accent\);/);
  assert.ok(page.includes(".tab .sound[hidden] { display: none; }"));
});
