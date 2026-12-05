/*
 * apppieces_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The editor in pieces.
 *
 * app.js had grown to twenty-eight thousand lines and was divided, by
 * subject, into itself and the app-*.js files beside it. They are plain
 * scripts sharing one scope, so the division changes nothing the program
 * does — as long as three things hold, none of which a browser will say
 * anything about until somebody trips over it. A piece that is not listed
 * in the page is a piece that is not there. A name declared in two pieces
 * is the second one, silently. And the editor must not start before its
 * last piece has been read.
 */

import { readFileSync, readdirSync } from "node:fs";
import { strict as assert } from "node:assert";
import test from "node:test";
import { appFiles, appSource } from "./appsource.mjs";

const read = (name) => readFileSync(new URL("./" + name, import.meta.url), "utf8");

test("every piece of the editor is loaded by the page, after app.js and in one run", () => {
  const listed = appFiles();
  assert.equal(listed[0], "app.js", "app.js is not the first piece");
  const onDisk = readdirSync(new URL("./", import.meta.url))
    .filter((f) => /^app(-[a-z]+)?\.js$/.test(f)).sort();
  assert.deepEqual([...listed].sort(), onDisk,
    "a piece is on the disk and not in the page, or the other way round");
  assert.equal(new Set(listed).size, listed.length, "a piece is listed twice");

  // One after another with nothing between: what the web build puts in
  // front of app.js then stands in front of all of it.
  const html = read("index.html");
  const scripts = [...html.matchAll(/<script src="([A-Za-z0-9_.-]+\.js)"><\/script>/g)].map((m) => m[1]);
  const at = scripts.indexOf("app.js");
  assert.deepEqual(scripts.slice(at, at + listed.length), listed);
});

test("the editor starts once, at the end of its last piece", () => {
  const files = appFiles();
  const starts = files.filter((f) => /^main\(\);$/m.test(read(f)));
  assert.deepEqual(starts, [files[files.length - 1]],
    "main() is called from a piece that is not the last, or from none");
  const last = read(files[files.length - 1]).trimEnd();
  assert.ok(last.endsWith("main();"), "something comes after the editor has been started");
});

test("no two pieces declare the same thing", () => {
  const seen = new Map();
  const twice = [];
  for (const f of appFiles()) {
    const src = read(f);
    for (const m of src.matchAll(/^(?:async function\*?|function\*?|const|let|var|class) +([A-Za-z_$][\w$]*)/gm)) {
      // Not what is written inside a template: the script console carries
      // whole example scripts as text, and a function in one of them is a
      // line of a string that happens to start in the first column.
      const before = src.slice(0, m.index).replace(/\\`/g, "");
      if ((before.match(/`/g) || []).length % 2 === 1) continue;
      if (seen.has(m[1])) twice.push(`${m[1]} in ${seen.get(m[1])} and ${f}`);
      else seen.set(m[1], f);
    }
  }
  assert.deepEqual(twice, []);
});

test("each piece says what it is and is not a module", () => {
  for (const f of appFiles()) {
    const src = read(f);
    assert.ok(src.startsWith("/*"), `${f} does not open by saying what it holds`);
    // A module has a scope of its own: nothing declared in one would be
    // known to the others, and the editor would be twenty-two strangers.
    assert.ok(!/^(import|export) /m.test(src), `${f} is written as a module`);
  }
  // And the whole is what the tests read.
  assert.ok(appSource().includes("function paletteAction"));
  assert.ok(appSource().includes("async function main("));
});
