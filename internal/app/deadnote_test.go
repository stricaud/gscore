/*
 * deadnote_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A dead note — an x on a guitar's string — is a muffled click, not the
 * note it is written on. Can't Stop strums five strings on every sixteenth
 * with four of them damped, and held out at their pitches they were a
 * semitone cluster in every one.
 */

package app

import (
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

func TestADeadNoteIsAClickAndTheFrettedOneRings(t *testing.T) {
	q := model.Duration{Num: 1, Den: 4}
	strum := &model.Chord{Dur: q, Notes: []*model.Note{
		{Pitch: model.Pitch{Step: model.StepE, Octave: 3}, Dur: q},
		{Pitch: model.Pitch{Step: model.StepF, Octave: 4}, Dur: q, Head: model.HeadX},
	}}
	alone := &model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: 4}, Dur: q, Head: model.HeadX}
	plain := &model.Note{Pitch: model.Pitch{Step: model.StepC, Octave: 4}, Dur: q}
	s := model.NewScore()
	p := s.Parts[0]
	p.Instrument = 29
	p.Measures = []*model.Measure{{Voices: []*model.Voice{{Elements: []model.Element{
		strum, alone, plain, &model.Rest{Dur: q},
	}}}}}

	pb := buildPlayback(s)
	if len(pb.Events) != 4 {
		t.Fatalf("%d sounds, want the strum's two, the dead note and the plain one", len(pb.Events))
	}
	held := func(e Event) float64 { return e.Dur * e.Gate }
	byMIDI := map[int][]Event{}
	for _, e := range pb.Events {
		byMIDI[e.MIDI] = append(byMIDI[e.MIDI], e)
	}
	fretted := byMIDI[model.Pitch{Step: model.StepE, Octave: 3}.MIDI()][0]
	damped := byMIDI[model.Pitch{Step: model.StepF, Octave: 4}.MIDI()][0]
	cs := byMIDI[model.Pitch{Step: model.StepC, Octave: 4}.MIDI()]
	if len(cs) != 2 {
		t.Fatalf("the two Cs sounded %d times", len(cs))
	}
	dead, rings := cs[0], cs[1]
	for name, e := range map[string]Event{"the damped string": damped, "the dead C": dead} {
		if held(e) > deadRing+1e-9 {
			t.Errorf("%s is held %.3fs, want a click of %.2fs", name, held(e), deadRing)
		}
		if e.Velocity >= rings.Velocity {
			t.Errorf("%s is struck at %d, as hard as a played note (%d)", name, e.Velocity, rings.Velocity)
		}
	}
	if held(fretted) < 0.1 || held(rings) < 0.1 {
		t.Errorf("the fretted notes are held %.3fs and %.3fs, and should ring",
			held(fretted), held(rings))
	}
}

func TestAnXOnADrumStaffIsStillACymbal(t *testing.T) {
	if isDead(model.HeadX, 42) {
		t.Error("the closed hi-hat is taken for a dead note")
	}
}
