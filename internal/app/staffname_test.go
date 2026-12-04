/*
 * staffname_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// A staff is called what somebody says it is called. The name came from
// wherever the staff did — "Voice", from a page that was read — and the
// only way to another was to choose the instrument again.
func TestAStaffCanBeNamed(t *testing.T) {
	h := newHarness(t)
	h.app.score.Parts[0].Name = "Voice"

	h.post("/api/staff?part=0&name=" + "Flute%201")
	if got := h.app.score.Parts[0].Name; got != "Flute 1" {
		t.Errorf("the staff is called %q, want Flute 1", got)
	}
	// No name at all takes it away: the staff goes by its instrument's.
	h.post("/api/staff?part=0&name=")
	if got := h.app.score.Parts[0].Name; got != "" {
		t.Errorf("the name was not cleared: %q", got)
	}
	// And saying nothing about the name leaves it alone.
	h.app.score.Parts[0].Name = "Oboe"
	h.post("/api/staff?part=0&hidden=0")
	if got := h.app.score.Parts[0].Name; got != "Oboe" {
		t.Errorf("hiding and showing the staff renamed it %q", got)
	}
}

// The two staves of a piano are named once, by the brace between them, and
// that is the name changed whichever of the two is asked about.
func TestAPianoIsNamedByItsBrace(t *testing.T) {
	h := newHarness(t)
	s := h.app.score
	lower := *s.Parts[0]
	s.Parts[0].Name, lower.Name = "Piano", "Voice P1"
	s.Parts = append(s.Parts, &lower)
	s.Groups = []model.StaffGroup{{First: 0, Last: 1, Symbol: model.GroupBrace, Name: "Piano"}}

	h.post("/api/staff?part=1&name=Harpsichord")
	if got := s.Groups[0].Name; got != "Harpsichord" {
		t.Errorf("the brace still says %q", got)
	}
	if s.Parts[1].Name != "Voice P1" {
		t.Errorf("the staff under the brace was renamed %q as well", s.Parts[1].Name)
	}
}
