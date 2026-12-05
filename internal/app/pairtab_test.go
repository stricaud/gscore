/*
 * pairtab_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
)

/*
 * A staff of pitches and its tablature are one line of music written twice.
 *
 * Asked for as three things, and they are one: a note written on the staff
 * is on the tab, a fret typed on the tab is on the staff, and a staff that
 * has no tab can be given one that shows what it already holds. The tab
 * holds no notes of its own — there is one copy of the music and two ways
 * of drawing it, so nothing has to be kept in step.
 */

// fretsDrawn is every fret number drawn on a tablature, in the order the
// engraver set them down.
func fretsDrawn(h *harness) string {
	h.t.Helper()
	lay := engrave.Engrave(h.app.score, h.app.engraving())
	var out []string
	for _, tx := range lay.Texts {
		// A fret is a figure set in the tablature's own small type.
		if tx.Size != 1.15 || tx.Anchor != "middle" || strings.Trim(tx.S, "0123456789") != "" {
			continue
		}
		out = append(out, tx.S)
	}
	return strings.Join(out, " ")
}

// A staff that already has notes is given a tablature, and the tablature
// shows them.
func TestAStaffIsGivenATablatureOfWhatItHolds(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 4; i++ {
		h.note(0, 0, 2+i, "quarter")
	}
	was := pitchesOn(h, 0, 0)

	got := h.post("/api/pairtab?part=0&tuning=guitar")
	if got["at"] != float64(1) || got["tuning"] != "guitar" {
		t.Errorf("the answer: %v", got)
	}
	s := h.app.score
	if len(s.Parts) != 2 {
		t.Fatalf("%d staves, want the staff and its tablature", len(s.Parts))
	}
	tab := s.Parts[1]
	if tab.Tab == nil || tab.MirrorOf == nil || *tab.MirrorOf != 0 || len(tab.Measures) != 0 {
		t.Fatalf("the staff added is not a tablature of the one above: %+v", tab)
	}
	if pitchesOn(h, 0, 0) != was {
		t.Errorf("the staff's notes changed: %s", pitchesOn(h, 0, 0))
	}
	// Joined as one instrument, the way a guitar part is printed.
	if len(s.Groups) != 1 || s.Groups[0].First != 0 || s.Groups[0].Last != 1 || !s.Groups[0].Barlines {
		t.Errorf("the pair is not joined: %+v", s.Groups)
	}
	// And the four notes are four frets on it.
	if got := strings.Fields(fretsDrawn(h)); len(got) != 4 {
		t.Errorf("the tablature draws %q for four notes", got)
	}
}

// A note written on the staff is a fret on the tablature, and a fret typed
// on the tablature is a note on the staff.
func TestAPairIsWrittenFromEitherStaff(t *testing.T) {
	h := newHarness(t)
	h.post("/api/pairtab?part=0&tuning=guitar")
	if got := fretsDrawn(h); got != "" {
		t.Fatalf("an empty pair draws frets: %q", got)
	}

	// On the staff.
	h.note(0, 0, 4, "quarter")
	one := strings.Fields(fretsDrawn(h))
	if len(one) != 1 {
		t.Fatalf("a note written on the staff is %q on the tablature", one)
	}

	// On the tablature: the open second string, which on a guitar is B.
	got := h.post("/api/fret?part=1&measure=0&string=2&fret=0&dur=quarter&at=1")
	if got["status"] != "ok" {
		t.Fatalf("typing a fret on the tablature: %v", got)
	}
	staff := h.app.score.Parts[0].Measures[0].Voices[0].Elements
	if len(staff) < 2 {
		t.Fatalf("the staff holds %d things after a fret was typed under it", len(staff))
	}
	typed, ok := staff[1].(*model.Note)
	if !ok || typed.Pitch.Step != model.StepB || typed.String != 2 || typed.Fret != 0 {
		t.Errorf("the fret typed is %+v on the staff", staff[1])
	}
	if two := strings.Fields(fretsDrawn(h)); len(two) != 2 {
		t.Errorf("the tablature draws %q for two notes", two)
	}
	// The tablature still holds nothing of its own: one copy of the music.
	if n := len(h.app.score.Parts[1].Measures); n != 0 {
		t.Errorf("the tablature has %d bars of its own", n)
	}

	// And taken away from either, it is gone from both.
	h.post("/api/delete?part=1&measure=0&index=1")
	if left := h.app.score.Parts[0].Measures[0].Voices[0].Elements; len(left) != 1 {
		t.Errorf("deleted on the tablature, the staff still holds %d", len(left))
	}
	if after := strings.Fields(fretsDrawn(h)); len(after) != 1 {
		t.Errorf("deleted on the tablature, it still draws %q", after)
	}
}

// Where there is no sense in it, it is refused in words and nothing is
// added.
func TestATablatureIsNotAddedWhereThereIsNoneToAdd(t *testing.T) {
	h := newHarness(t)
	h.post("/api/pairtab?part=0")
	for _, c := range []struct{ ask, why string }{
		{"/api/pairtab?part=0", "has its tablature already"},
		{"/api/pairtab?part=1", "already the tablature"},
		{"/api/pairtab?part=7", "no such staff"},
		{"/api/pairtab?part=0&tuning=zither-of-my-own", "no tuning called"},
	} {
		if msg := h.fails(c.ask); !strings.Contains(msg, c.why) {
			t.Errorf("%s was answered %q, want something about %q", c.ask, msg, c.why)
		}
	}
	if n := len(h.app.score.Parts); n != 2 {
		t.Errorf("%d staves after the refusals, want the two there were", n)
	}
	h.app.score.Parts = h.app.score.Parts[:1]
	h.app.score.Groups = nil
	h.app.score.Parts[0].Clef = model.Percussion
	if msg := h.fails("/api/pairtab?part=0"); !strings.Contains(msg, "drum") {
		t.Errorf("a drum staff was answered %q", msg)
	}
}

// Put in among other staves, everything that points at a staff by number
// still points at the staff it meant.
func TestATablatureAddedKeepsTheOtherStavesWhereTheyWere(t *testing.T) {
	s := model.NewScore()
	mk := func(name string) *model.Part {
		p := *s.Parts[0]
		p.Name = name
		return &p
	}
	s.Parts = []*model.Part{mk("Flute"), mk("Guitar"), mk("Piano"), mk("Piano left")}
	s.Groups = []model.StaffGroup{
		{First: 0, Last: 1, Symbol: model.GroupBracket},
		{First: 2, Last: 3, Symbol: model.GroupBrace, Name: "Piano"},
	}
	tab, _ := model.TuningNamed("guitar")
	if err := s.PairWithTab(1, tab); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range s.Parts {
		names = append(names, p.Name)
	}
	if got := strings.Join(names, ","); got != "Flute,Guitar,,Piano,Piano left" {
		t.Errorf("the staves are now %s", got)
	}
	want := []model.StaffGroup{
		// The family the guitar was the last of takes its tablature in.
		{First: 0, Last: 2, Symbol: model.GroupBracket},
		// The piano has moved down one and is still the piano.
		{First: 3, Last: 4, Symbol: model.GroupBrace, Name: "Piano"},
		{First: 1, Last: 2, Symbol: model.GroupLine, Barlines: true, Name: "Guitar"},
	}
	if len(s.Groups) != len(want) {
		t.Fatalf("groups: %+v", s.Groups)
	}
	for i, g := range want {
		if s.Groups[i] != g {
			t.Errorf("group %d is %+v, want %+v", i, s.Groups[i], g)
		}
	}
	if m := s.Parts[2].MirrorOf; m == nil || *m != 1 {
		t.Errorf("the tablature shows staff %v, want the guitar", m)
	}
}
