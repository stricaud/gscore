/*
 * figures_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A figured bass is still there when the score is opened again: every
 * stack, where in its note it stands, and each row as it was written.
 */

package gscore

import (
	"reflect"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

func TestAFiguredBassSurvivesTheFile(t *testing.T) {
	want := []model.FiguredBass{
		{Figures: []model.Figure{
			{Number: 7, Hold: model.Duration{Num: 3, Den: 2}},
			{Number: 5, Accidental: model.Flat},
			{Accidental: model.Sharp, Parens: true},
		}},
		{After: model.Duration{Num: 1, Den: 4}, Figures: []model.Figure{
			{}, // a row left empty, to keep the one under it in its place
			{Number: 6, Accidental: model.Sharp, AccidentalAfter: true, Stroke: 1},
			{Number: 4, Accidental: model.Natural, Stroke: -1},
		}},
	}
	s := model.NewScore()
	n := &model.Note{Pitch: model.Pitch{Step: model.StepD, Octave: 3},
		Dur: model.Duration{Num: 1, Den: 1}}
	n.Marks.Figures = want
	s.Parts[0].Measures[0].Voices[0].Elements = []model.Element{n}

	back := roundTrip(t, s)
	got := back.Parts[0].Measures[0].Voices[0].Elements[0].(*model.Note).Marks.Figures
	if len(got) != len(want) {
		t.Fatalf("%d stacks came back of %d", len(got), len(want))
	}
	for i := range want {
		if got[i].After.Cmp(want[i].After) != 0 && !(got[i].After.IsZero() && want[i].After.IsZero()) {
			t.Errorf("stack %d stands %v into its note, want %v", i+1, got[i].After, want[i].After)
		}
		if len(got[i].Figures) != len(want[i].Figures) {
			t.Fatalf("stack %d has %d rows, want %d", i+1, len(got[i].Figures), len(want[i].Figures))
		}
		for j, w := range want[i].Figures {
			g := got[i].Figures[j]
			held := g.Hold.IsZero() && w.Hold.IsZero() || !g.Hold.IsZero() && !w.Hold.IsZero() && g.Hold.Cmp(w.Hold) == 0
			g.Hold, w.Hold = model.Duration{}, model.Duration{}
			if !reflect.DeepEqual(g, w) || !held {
				t.Errorf("row %d of stack %d came back as %+v, want %+v", j+1, i+1, got[i].Figures[j], want[i].Figures[j])
			}
		}
	}

	// And a copy of the note is a copy of its figures, not the same ones.
	c := model.CloneMarks(n.Marks)
	c.Figures[0].Figures[0].Number = 9
	if n.Marks.Figures[0].Figures[0].Number != 7 {
		t.Error("changing a copy's figures changed the original's")
	}
}
