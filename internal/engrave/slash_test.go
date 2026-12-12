/*
 * slash_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Slash notation on the page: on the middle line whatever note it was
 * entered as, with no accidental and no ledger line, one slash for a chord,
 * and no stem where the note is written without one.
 */

package engrave

import (
	"math"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

func slashBar(els ...model.Element) *Layout {
	s := model.NewScore()
	p := s.Parts[0]
	p.Clef = model.Treble
	p.Time = model.TimeSignature{Beats: 4, BeatValue: 4}
	p.Measures = []*model.Measure{{Voices: []*model.Voice{{Elements: els}}, RightBarline: model.BarSingle}}
	return Engrave(s, DefaultOptions())
}

func slashAt(p model.Pitch, stemless bool) *model.Note {
	n := &model.Note{Pitch: p, Dur: model.Duration{Num: 1, Den: 4}, Head: model.HeadSlash}
	n.Stemless = stemless
	return n
}

func TestASlashSitsOnTheMiddleLineWhateverItsPitch(t *testing.T) {
	lay := slashBar(
		slashAt(model.Pitch{Step: model.StepC, Octave: 4}, false), // a ledger line under
		slashAt(model.Pitch{Step: model.StepA, Octave: 5}, false), // a ledger line over
		slashAt(model.Pitch{Step: model.StepF, Octave: 4, Alter: 1}, false),
		&model.Chord{Dur: model.Duration{Num: 1, Den: 4}, Notes: []*model.Note{
			{Pitch: model.Pitch{Step: model.StepC, Octave: 4}, Dur: model.Duration{Num: 1, Den: 4}, Head: model.HeadSlash},
			{Pitch: model.Pitch{Step: model.StepE, Octave: 4}, Dur: model.Duration{Num: 1, Den: 4}, Head: model.HeadSlash},
			{Pitch: model.Pitch{Step: model.StepG, Octave: 4}, Dur: model.Duration{Num: 1, Den: 4}, Head: model.HeadSlash},
		}},
	)
	middle := lay.Hits[0].StaffTop + stepY(middleStep)
	var slashes []Glyph
	for _, g := range lay.Glyphs {
		if strings.HasPrefix(g.Name, "noteheadSlash") {
			slashes = append(slashes, g)
		}
		if strings.HasPrefix(g.Name, "accidental") {
			t.Errorf("a slash was given an accidental: %s", g.Name)
		}
	}
	// Four: the chord of three is one slash.
	if len(slashes) != 4 {
		t.Fatalf("%d slashes drawn, want four", len(slashes))
	}
	for i, g := range slashes {
		if math.Abs(g.Y-middle) > 1e-6 {
			t.Errorf("slash %d is at %.2f, the middle line at %.2f", i+1, g.Y, middle)
		}
	}
	// No ledger lines: nothing short and level outside the staff.
	for _, l := range lay.Lines {
		if l.Y1 == l.Y2 && (l.Y1 < lay.Hits[0].StaffTop-0.1 || l.Y1 > lay.Hits[0].StaffTop+staffHeight+0.1) {
			t.Errorf("a line drawn off the staff at %.2f, a ledger line for a slash", l.Y1)
		}
	}
}

func TestABeatSlashHasNoStem(t *testing.T) {
	stems := func(stemless bool) int {
		var els []model.Element
		for i := 0; i < 4; i++ {
			els = append(els, slashAt(model.Pitch{Step: model.StepB, Octave: 4}, stemless))
		}
		n := 0
		for _, l := range slashBar(els...).Lines {
			if l.X1 == l.X2 && math.Abs(l.Y2-l.Y1) > 2 && math.Abs(l.Y2-l.Y1) < staffHeight+0.1 {
				n++
			}
		}
		return n
	}
	with, without := stems(false), stems(true)
	if with-without != 4 {
		t.Errorf("rhythmic slashes draw %d stems more than beat slashes, want 4", with-without)
	}
}
