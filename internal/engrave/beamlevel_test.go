/*
 * beamlevel_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import (
	"math"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

/*
 * A beam lies level over a figure that turns back on itself.
 *
 * A beam's slant says where the notes under it are heading. Drawn from the
 * first note to the last, the beam over C c C c climbed an octave's worth,
 * as though the figure did; set beside LilyPond's page of the same bar it
 * was the one line on the page pointing somewhere the music was not going.
 */

// steps are the staff positions of a group's notes, the beam above them.
func turnsBack(up bool, steps ...int) bool {
	g := make([]*placed, len(steps))
	for i, s := range steps {
		g[i] = &placed{lo: s, hi: s}
	}
	return beamTurnsBack(g, up)
}

func TestWhichFiguresABeamLiesLevelOver(t *testing.T) {
	for _, c := range []struct {
		name  string
		steps []int
		level bool
	}{
		{"a run upwards", []int{0, 1, 2, 3}, false},
		{"a run downwards", []int{7, 6, 5, 4}, false},
		{"a run that begins by repeating its first note", []int{7, 7, 6, 5}, false},
		{"upwards by a turn that stays inside its ends", []int{0, 2, 1, 3}, false},
		{"low high low high", []int{0, 7, 0, 7}, true},
		{"high low high low", []int{7, 0, 7, 0}, true},
		{"a third rocked back and forth", []int{2, 4, 2, 4}, true},
		{"out and back to where it began", []int{4, 5, 6, 4}, true},
		{"every inner note nearer the beam than both ends", []int{2, 5, 6, 3}, true},
		{"inner notes outside its ends on both sides", []int{3, 6, 1, 4}, true},
		{"two notes, which have nothing between them", []int{0, 7}, false},
	} {
		if got := turnsBack(true, c.steps...); got != c.level {
			t.Errorf("%s (%v): level %v, want %v", c.name, c.steps, got, c.level)
		}
	}
	// With the beam under the notes it is the low ones that are near it:
	// the same figures upside down.
	if !turnsBack(false, 7, 0, 7, 0) || turnsBack(false, 7, 6, 5, 4) {
		t.Error("with the beam below, the rule is not the same one turned over")
	}
	if !turnsBack(false, 6, 3, 2, 5) {
		t.Error("with the beam below, inner notes all nearer it than both ends are not level")
	}
}

// beamsOf is the slant of each primary beam in a bar of eighths.
func beamsOf(t *testing.T, opt Options, steps ...model.Pitch) []float64 {
	t.Helper()
	s := model.NewScore()
	var els []model.Element
	for _, p := range steps {
		els = append(els, &model.Note{Pitch: p, Dur: model.Duration{Num: 1, Den: 8}})
	}
	s.Parts[0].Measures[0].Voices[0].Elements = els
	opt.Mode = Strip
	lay := Engrave(s, opt)
	var out []float64
	for _, q := range lay.Quads {
		out = append(out, q.Y[1]-q.Y[0])
	}
	return out
}

func TestABeamIsLevelOverAFigureThatGoesNowhere(t *testing.T) {
	at := func(step model.Step, octave int) model.Pitch { return model.Pitch{Step: step, Octave: octave} }
	c4, c5 := at(model.StepC, 4), at(model.StepC, 5)
	rocked := beamsOf(t, DefaultOptions(), c4, c5, c4, c5, c4, c5, c4, c5)
	if len(rocked) != 2 {
		t.Fatalf("%d beams over eight eighths, want two", len(rocked))
	}
	for i, fall := range rocked {
		if math.Abs(fall) > 1e-9 {
			t.Errorf("beam %d over C c C c falls %.2f spaces, want it level", i+1, fall)
		}
	}
	// A run still slants, and the way it runs.
	e4, f4, g4, a4 := at(model.StepE, 4), at(model.StepF, 4), at(model.StepG, 4), at(model.StepA, 4)
	run := beamsOf(t, DefaultOptions(), e4, f4, g4, a4, a4, g4, f4, e4)
	if len(run) != 2 || run[0] >= 0 || run[1] <= 0 {
		t.Fatalf("over a run up and a run down the beams fall %v", run)
	}
	// And by as much as it is allowed: half the slant asked for is half the
	// fall, and none is every beam level.
	half := DefaultOptions()
	half.Spacings.BeamSlant = 0.5
	if got := beamsOf(t, half, e4, f4, g4, a4, a4, g4, f4, e4); math.Abs(got[0]) > math.Abs(run[0])/2+1e-9 || got[0] == 0 {
		t.Errorf("at half the slant the beam falls %.3f, and %.3f at the whole of it", got[0], run[0])
	}
	flat := DefaultOptions()
	flat.Spacings.BeamSlant = 0
	if got := beamsOf(t, flat, e4, f4, g4, a4, a4, g4, f4, e4); got[0] != 0 || got[1] != 0 {
		t.Errorf("with no slant allowed the beams fall %v", got)
	}
}
