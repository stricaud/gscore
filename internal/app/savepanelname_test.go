/*
 * savepanelname_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The name the Mac's save panel opens on: one extension, not two.
 */

package app

import (
	"os"
	"strings"
	"testing"
)

// A score read from a PDF and saved for the first time was offered as
// "untitled.gscore.gscore": the panel knows the file is a .gscore and adds
// the extension itself, to a name that had it already.
func TestTheSavePanelIsNotGivenTheExtensionTwice(t *testing.T) {
	for _, c := range []struct {
		name  string
		typed bool
		want  string
	}{
		{"untitled.gscore", true, "untitled"},
		{"Black-and-Tan-Fantasy.gscore", true, "Black-and-Tan-Fantasy"},
		{"Op. 27 no. 2.gscore", true, "Op. 27 no. 2"},
		{"LOUD.GSCORE", true, "LOUD"},
		// The panel is told nothing about an export, and adds nothing.
		{"untitled.pdf", false, "untitled.pdf"},
		{"untitled.gscore", false, "untitled.gscore"},
		{"untitled", true, "untitled"},
	} {
		if got := savePanelName(c.name, c.typed); got != c.want {
			t.Errorf("%q, typed %v: the panel opens on %q, want %q", c.name, c.typed, got, c.want)
		}
	}
	// What comes back is a .gscore whichever way the panel behaved.
	for path, want := range map[string]string{
		"/scores/untitled.gscore": "/scores/untitled.gscore",
		"/scores/untitled":        "/scores/untitled.gscore",
		"/scores/Op. 27 no. 2":    "/scores/Op. 27 no. 2.gscore",
		"/scores/x.GSCORE":        "/scores/x.GSCORE",
	} {
		if got := asGscore(path); got != want {
			t.Errorf("%q is saved as %q, want %q", path, got, want)
		}
	}
	// And the name suggested for a score read from a PDF has one extension
	// to take off.
	h := newHarness(t)
	h.app.mu.Lock()
	h.app.filename = "/somewhere/untitled.pdf"
	h.app.mu.Unlock()
	if got := h.app.suggestedName(); got != "untitled.gscore" {
		t.Errorf("a score from untitled.pdf is suggested as %q", got)
	}
	if got := savePanelName(h.app.suggestedName(), true); got != "untitled" {
		t.Errorf("the panel opens on %q", got)
	}
	// The handler uses both, where the panel is the system's own.
	src, err := os.ReadFile("filedialog.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"desktop.SavePanel(dir, savePanelName(name, lockable), lockable, locked)",
		"path = asGscore(path)",
	} {
		if !strings.Contains(string(src), want) {
			t.Errorf("the save handler no longer has %q", want)
		}
	}
}
