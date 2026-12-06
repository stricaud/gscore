/*
 * lanes_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * One of Dorico's voices whose notes overlap is dealt into several of
 * gscore's for the whole flow; in each bar those are put back into one
 * wherever they fit, and a slur from one note to the next keeps the second
 * in the first one's line.
 */

package dorico

import (
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// The left hand of the Nachtlied's rehearsal piano, bars 18 to 20, a bar
// earlier: an octave held over the barline while a third note is struck,
// that one slurred into the chord after it, and the chord held over into a
// bar with a rest in it.
func heldIntoAPhrase(t *testing.T) *model.Part {
	t.Helper()
	raw := built(t, [2]string{"4", "4"}, "C", []played{
		{at: "0", dur: "1", pitch: 45},
		{at: "1", dur: "5", pitch: 57}, // over the barline
		{at: "2", dur: "4", pitch: 45}, // and this
		{at: "4", dur: "2", pitch: 50}, // struck with them, slurred on
		{at: "6", dur: "3", pitch: 38}, // into this chord,
		{at: "6", dur: "3", pitch: 50}, // held into the next bar
		{at: "10", dur: "2", pitch: 43},
		{at: "10", dur: "2", pitch: 59},
	}, slurOver("4", "2"))
	return read(t, raw)[0].Parts[0]
}

func TestNotesStruckTogetherAreOneChordAgain(t *testing.T) {
	p := heldIntoAPhrase(t)
	// The first bar does need two voices: the octave's two notes begin
	// apart and are both still sounding at the barline.
	if n := len(p.Measures[0].Voices); n != 2 {
		t.Errorf("bar 1 came out as %d voices, want 2", n)
	}
	m := p.Measures[1]
	if len(m.Voices) != 1 {
		t.Fatalf("bar 2 came out as %d voices, want 1: %s",
			len(m.Voices), notesOf(t, p, 1))
	}
	if got := notesOf(t, p, 1); got != "[A2 D3 A3]/1/2 [D2 D3]/1/2 |" {
		t.Errorf("bar 2 reads %q", got)
	}
	// Each notehead keeps its own tie: two are held over, one is new.
	ch := m.Voices[0].Elements[0].(*model.Chord)
	if ch.TieStop {
		t.Error("the whole chord is tied back, and one of its notes is struck new")
	}
	for _, n := range ch.Notes {
		held := n.Pitch.String() != "D3"
		if n.TieStop != held {
			t.Errorf("%s tied back: %v, want %v", n.Pitch, n.TieStop, held)
		}
	}
}

func TestASlurIntoTheNextNoteStaysInItsLine(t *testing.T) {
	p := heldIntoAPhrase(t)
	// The phrase opens on the chord the slurred note became part of, and
	// closes on the end of the chord it leads into, in the next bar — in
	// the same voice both times, which is the one the curve is drawn in.
	if got := phrase(p, 1); got != "chord( chord" {
		t.Errorf("bar 2 reads %q", got)
	}
	if got := phrase(p, 2); got != "chord) r chord" {
		t.Errorf("bar 3 reads %q", got)
	}
	// And the rest between the chords is printed, as it is for any voice
	// alone on its staff.
	m := p.Measures[2]
	if len(m.Voices) != 1 {
		t.Fatalf("bar 3 came out as %d voices, want 1", len(m.Voices))
	}
	if r, ok := m.Voices[0].Elements[1].(*model.Rest); !ok || r.Hidden {
		t.Errorf("the rest on beat two is %#v, want one printed", m.Voices[0].Elements[1])
	}
}

func TestAPhraseInAnotherLineDoesNotTakeTheNote(t *testing.T) {
	// A run in the bass under a held octave, the two beginning together and
	// the slur over the run. The run's last note is slurred from the beat
	// too, and must not be dealt to the octave's line for it.
	raw := built(t, [2]string{"4", "4"}, "C", []played{
		{at: "0", dur: "1", pitch: 31},
		{at: "0", dur: "5/4", pitch: 43},
		{at: "5/4", dur: "1/4", pitch: 58},
		{at: "3/2", dur: "1/4", pitch: 63},
		{at: "7/4", dur: "1/4", pitch: 67},
	}, slurOver("0", "7/4"))
	p := read(t, raw)[0].Parts[0]
	if got := phrase(p, 0); got != "chord( G2 Bb3 Eb4 G4) r" {
		t.Errorf("the bar reads %q: %s", got, notesOf(t, p, 0))
	}
}
