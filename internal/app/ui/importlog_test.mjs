/*
 * importlog_test.mjs
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Help ▸ Lines that could not be read is about the score in front. Its
 * command is named as the imports are, and was sent where they are sent:
 * to a tab of its own, where it listed what an empty score had failed to
 * read, which is nothing.
 */

import { strict as assert } from "node:assert";
import test from "node:test";
import { appSource } from "./appsource.mjs";

const src = appSource();
const m = src.match(/^function bringsAScore\([\s\S]*?^}/m);
const bringsAScore = new Function(m[0] + "\nreturn bringsAScore;")();

test("the log of what was not read is shown in the tab it is about", () => {
  assert.equal(bringsAScore("import-log"), false);
  // What does bring a score in still goes to a tab of its own.
  for (const name of ["new", "open", "import-web", "import-pdf", "import-images",
    "open-recent-2", "open-path:/music/a.gscore"]) {
    assert.equal(bringsAScore(name), true, name);
  }
  for (const name of ["save", "about", "playback-sound"]) {
    assert.equal(bringsAScore(name), false, name);
  }
});

test("a read with a note and no warning says nothing in front of the score", () => {
  // The question in front of a score just opened is asked of its warning,
  // and a score with a log and no warning is not asked about.
  assert.match(src, /const key = i\.warning \? \(i\.filename \|\| ""\) \+ "\\n" \+ i\.warning : "";/);
  assert.match(src, /importLog = i\.log \|\| \[\];\s*if \(i\.warning\) \{/);
});
