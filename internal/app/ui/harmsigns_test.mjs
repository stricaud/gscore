/*
 * harmsigns_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The notes the Harmonics window lists are set in italics, and the text
 * face has no italic sharp. Asked for one, a browser looks through other
 * fonts, and Chromium came back with a block of lines where the sign should
 * be: "D♯5" read as "D≣5". The sign is stood upright, which is the one the
 * face has.
 */

import { readFileSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const src = appSource();
const css = readFileSync(new URL("./style.css", import.meta.url), "utf8");

const m = src.match(/^function uprightSigns\([\s\S]*?^}/m);
const uprightSigns = new Function("escapeHTML", m[0] + "\nreturn uprightSigns;")(
  (s) => String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;"));

test("a sharp or a flat in a note's name is stood upright", () => {
  assert.equal(uprightSigns("D♯5"), 'D<span class="sign">♯</span>5');
  assert.equal(uprightSigns("B♭3"), 'B<span class="sign">♭</span>3');
  assert.equal(uprightSigns("F♮4"), 'F<span class="sign">♮</span>4');
  // A name with no sign is the name, and whatever is in it is still text.
  assert.equal(uprightSigns("C4"), "C4");
  assert.equal(uprightSigns("<b>"), "&lt;b>");
});

test("the Harmonics window writes its notes that way, and the sign is upright there", () => {
  assert.ok(src.includes('<em style="color:${colour}">${uprightSigns(n.name)}</em>'));
  assert.ok(css.includes("#harm-where .sign { font-style: normal; }"));
});
