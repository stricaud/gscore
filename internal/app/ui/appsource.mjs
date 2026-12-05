/*
 * appsource.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The editor's own script, whole, for the tests that read it.
 *
 * The editor is app.js and the app-*.js files beside it: one program in one
 * scope, divided by subject. A test that lifts a function out of the source
 * to run it should not have to know which piece the function is kept in —
 * and must not break the day one is moved from a piece to another — so the
 * tests read the lot, joined in the order the page loads it.
 *
 * Which files, and in what order, is read from index.html and written down
 * nowhere else: the page is what actually decides.
 */

import { readFileSync } from "node:fs";

const read = (name) => readFileSync(new URL("./" + name, import.meta.url), "utf8");

// appFiles is the pieces of the editor, in the order index.html loads them.
export function appFiles() {
  const html = read("index.html");
  return [...html.matchAll(/<script src="(app(?:-[a-z]+)?\.js)"><\/script>/g)].map((m) => m[1]);
}

// appSource is all of them as one text.
export function appSource() {
  return appFiles().map(read).join("\n");
}
