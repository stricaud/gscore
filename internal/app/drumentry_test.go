/*
 * drumentry_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Drums struck together, and a drum changed for the next on its line.
 */

package app

import (
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// drumStaff makes the first staff a drum staff with one empty bar.
func drumStaff(h *harness) *model.Part {
	p := h.app.score.Parts[0]
	p.Clef = model.Percussion
	p.Measures = []*model.Measure{{Voices: []*model.Voice{{}}}}
	return p
}

func TestADrumIsAddedToTheBeatAsADrum(t *testing.T) {
	h := newHarness(t)
	p := drumStaff(h)
	h.post("/api/insert?part=0&measure=0&at=0&step=10&dur=eighth&kind=note&drum=42")
	h.post("/api/addpitch?part=0&measure=0&index=0&drum=36")
	h.post("/api/addpitch?part=0&measure=0&index=0&drum=38")

	ch, ok := p.Measures[0].Voices[0].Elements[0].(*model.Chord)
	if !ok {
		t.Fatalf("the beat is %T, want the three drums struck together",
			p.Measures[0].Voices[0].Elements[0])
	}
	want := map[int]model.NoteheadKind{42: model.HeadX, 36: model.HeadNormal, 38: model.HeadNormal}
	if len(ch.Notes) != 3 {
		t.Fatalf("the beat holds %d noteheads, want 3", len(ch.Notes))
	}
	for _, n := range ch.Notes {
		head, ok := want[n.Percussion]
		if !ok || n.Head != head {
			t.Errorf("a notehead is key %d drawn %v", n.Percussion, n.Head)
		}
		pn, _ := drumByKey(n.Percussion)
		if n.Pitch != pitchForStep(model.Percussion, pn.Step) {
			t.Errorf("the %s is on %v, not its own line", pn.Name, n.Pitch)
		}
	}
	// The same drum twice is refused, by name.
	got := h.postFails("/api/addpitch?part=0&measure=0&index=0&drum=42")
	if !strings.Contains(got, "hi-hat closed") {
		t.Errorf("the second hi-hat was refused with %q", got)
	}
}

func TestAHandPercussionPadWritesItsDrum(t *testing.T) {
	// The tambourine is on the large kit's pads, not the standard kit's.
	h := newHarness(t)
	p := drumStaff(h)
	h.post("/api/insert?part=0&measure=0&at=0&step=14&dur=quarter&kind=note&drum=54")
	n := p.Measures[0].Voices[0].Elements[0].(*model.Note)
	if n.Percussion != 54 || n.Head != model.HeadX {
		t.Errorf("the tambourine came out as key %d drawn %v", n.Percussion, n.Head)
	}
}

func TestPlusAndMinusStepThroughTheDrumsOnALine(t *testing.T) {
	h := newHarness(t)
	p := drumStaff(h)
	h.post("/api/insert?part=0&measure=0&at=0&step=10&dur=quarter&kind=note&drum=42")
	n := func() *model.Note { return p.Measures[0].Voices[0].Elements[0].(*model.Note) }

	d := h.post("/api/drumcycle?part=0&measure=0&at=1&delta=1")
	if n().Percussion != 46 || n().Head != model.HeadCircleX || d["name"] != "Hi-hat open" {
		t.Errorf("+ made the closed hi-hat key %d drawn %v (%v)", n().Percussion, n().Head, d["name"])
	}
	h.post("/api/drumcycle?part=0&measure=0&at=1&delta=-1")
	if n().Percussion != 42 || n().Head != model.HeadX {
		t.Errorf("− did not bring the closed hi-hat back: key %d", n().Percussion)
	}

	// The bass drum has its line to itself.
	h.post("/api/insert?part=0&measure=0&at=1&step=1&dur=quarter&kind=note&drum=36")
	got := h.postFails("/api/drumcycle?part=0&measure=0&at=2&delta=1")
	if !strings.Contains(got, "no other drum") {
		t.Errorf("cycling the bass drum said %q", got)
	}
}
