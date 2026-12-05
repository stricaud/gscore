/*
 * figures_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The figures under a continuo line.
 *
 * They are read across a system as one row, so they are set as one: every
 * stack's top figure at the same height, under the lowest thing any of them
 * stands under. A number is centred on its notehead with its sign hung
 * outside it; a figure that changes while the bass holds stands where in
 * the note it changes; and a figure that is held has a line after it for as
 * long as it is, over the barline where that is where it goes.
 */

package engrave

import (
	"math"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// figured is three bars of a bass line with figures under it.
func figured() *model.Score {
	s := model.NewScore()
	p := s.Parts[0]
	p.Clef = model.Bass
	note := func(step model.Step, octave, num, den int, figs ...model.FiguredBass) *model.Note {
		n := &model.Note{Pitch: model.Pitch{Step: step, Octave: octave},
			Dur: model.Duration{Num: num, Den: den}}
		n.Marks.Figures = figs
		return n
	}
	rows := func(f ...model.Figure) model.FiguredBass { return model.FiguredBass{Figures: f} }
	quarter := model.Duration{Num: 1, Den: 4}

	// A held D with the harmony moving over it, a raised sixth, and a
	// figure under a note two ledger lines below the staff, which the whole
	// row has to go under.
	late := rows(model.Figure{Accidental: model.Sharp})
	late.After = quarter
	one := []model.Element{
		note(model.StepD, 3, 1, 2, rows(model.Figure{Number: 6}), late),
		note(model.StepF, 3, 1, 4, rows(model.Figure{Number: 6, Accidental: model.Sharp, Stroke: 1})),
		note(model.StepC, 2, 1, 4, rows(model.Figure{Number: 4})),
	}
	// A seventh held a bar and a half over a flattened fifth that is not.
	two := []model.Element{
		note(model.StepA, 2, 1, 1, rows(
			model.Figure{Number: 7, Hold: model.Duration{Num: 3, Den: 2}},
			model.Figure{Number: 5, Accidental: model.Flat})),
	}
	three := []model.Element{
		note(model.StepG, 2, 1, 4), note(model.StepA, 2, 1, 4),
		note(model.StepB, 2, 1, 4), note(model.StepC, 3, 1, 4),
	}
	p.Measures = nil
	for _, els := range [][]model.Element{one, two, three} {
		p.Measures = append(p.Measures, &model.Measure{
			Voices: []*model.Voice{{Elements: els}},
		})
	}
	return s
}

// figuresDrawn is the figured bass of a layout: its glyphs by name, and the
// lines at the height of one of its rows.
func figuresDrawn(lay *Layout) (glyphs []Glyph) {
	for _, g := range lay.Glyphs {
		if strings.HasPrefix(g.Name, "figbass") {
			glyphs = append(glyphs, g)
		}
	}
	return glyphs
}

func TestFiguresAreSetInOneRowUnderEverythingOnTheirStaff(t *testing.T) {
	lay := Engrave(figured(), figureOptions())
	got := figuresDrawn(lay)
	var names []string
	for _, g := range got {
		names = append(names, g.Name)
	}
	// In the order written: the 6, the sharp alone, the stroked 6 with no
	// sign beside it, the 4, then 7 over a flat and its 5.
	if s := strings.Join(names, " "); s != "figbass6 figbassSharp figbass6Raised figbass4 figbass7 figbassFlat figbass5" {
		t.Fatalf("the figures drawn are %s", s)
	}
	by := map[string]Glyph{}
	for _, g := range got {
		by[g.Name] = g
	}

	// One row: every top figure on one line, and the second row a row under.
	top := by["figbass6"].Y
	for _, name := range []string{"figbassSharp", "figbass6Raised", "figbass4", "figbass7"} {
		if math.Abs(by[name].Y-top) > 1e-6 {
			t.Errorf("%s is at %.2f and the row is at %.2f", name, by[name].Y, top)
		}
	}
	if d := by["figbass5"].Y - top; math.Abs(d-figureLine) > 1e-6 {
		t.Errorf("the second row is %.2f under the first, want %.2f", d, figureLine)
	}
	if by["figbassFlat"].Y != by["figbass5"].Y || by["figbassFlat"].X >= by["figbass5"].X {
		t.Error("the flat is not in front of its 5")
	}

	// Under the lowest note that is figured, which is two ledger lines
	// down: the 6 could stand a good deal higher by itself, and does not,
	// because the row is one row.
	low := 0.0
	for _, g := range lay.Glyphs {
		if strings.HasPrefix(g.Name, "notehead") && g.Y > low {
			low = g.Y
		}
	}
	if top-figureHigh < low+0.5 {
		t.Errorf("the row's top is at %.2f and the lowest note at %.2f", top-figureHigh, low)
	}

	// A number is centred on its notehead; a figure a quarter into a half
	// note stands a quarter into it, between that note and the next.
	var heads []Glyph
	for _, g := range lay.Glyphs {
		if strings.HasPrefix(g.Name, "notehead") {
			heads = append(heads, g)
		}
	}
	centre := func(g Glyph) float64 { return g.X + glyphWidth(g)/2 }
	if d := centre(by["figbass6"]) - centre(heads[0]); math.Abs(d) > 0.05 {
		t.Errorf("the 6 is %.2f off the middle of its note", d)
	}
	mid := centre(by["figbassSharp"])
	if mid <= centre(heads[0])+0.5 || mid >= centre(heads[1])-0.5 {
		t.Errorf("the sharp is at %.2f, and its bar's first two notes at %.2f and %.2f",
			mid, centre(heads[0]), centre(heads[1]))
	}
}

func TestAHeldFigureHasALineForAsLongAsItIsHeld(t *testing.T) {
	lay := Engrave(figured(), figureOptions())
	got := figuresDrawn(lay)
	var seven Glyph
	for _, g := range got {
		if g.Name == "figbass7" {
			seven = g
		}
	}
	// The lines at the height of the 7: one after it to the end of its bar,
	// and one through the first half of the bar after.
	var lines []Line
	for _, l := range lay.Lines {
		if l.Y1 == l.Y2 && math.Abs(l.Y1-(seven.Y-figureHigh/2)) < 1e-6 &&
			l.Thickness == figureHoldWeight {
			lines = append(lines, l)
		}
	}
	if len(lines) != 2 {
		t.Fatalf("%d lines hold the 7, want one in its bar and one in the next", len(lines))
	}
	if lines[0].X1 < seven.X+glyphWidth(seven) {
		t.Error("the line begins inside the figure it holds")
	}
	// The bar after: from where it begins to the third of its four notes.
	var heads []Glyph
	for _, g := range lay.Glyphs {
		if strings.HasPrefix(g.Name, "notehead") {
			heads = append(heads, g)
		}
	}
	third := heads[len(heads)-2]
	second := heads[len(heads)-3]
	if lines[1].X1 <= lines[0].X2 || lines[1].X2 <= second.X || lines[1].X2 >= third.X+glyphWidth(third) {
		t.Errorf("the second line runs %.2f to %.2f; the bar's second and third notes are at %.2f and %.2f",
			lines[1].X1, lines[1].X2, second.X, third.X)
	}
	// The 5 under it is not held, and has no line.
	for _, l := range lay.Lines {
		if l.Thickness == figureHoldWeight && l.Y1 == l.Y2 && math.Abs(l.Y1-(seven.Y+figureLine-figureHigh/2)) < 1e-6 {
			t.Error("the 5 has a line and was not held")
		}
	}
}

func TestAFigureIsSetInTheFiguresTheFontCutsForIt(t *testing.T) {
	names := func(f model.Figure) string {
		got, _, _, _ := figureGlyphs(f)
		return strings.Join(got, " ")
	}
	for _, c := range []struct {
		f    model.Figure
		want string
	}{
		{model.Figure{Number: 6}, "figbass6"},
		{model.Figure{Number: 10}, "figbass1 figbass0"},
		{model.Figure{Accidental: model.Natural}, "figbassNatural"},
		{model.Figure{Number: 6, Accidental: model.Flat}, "figbassFlat figbass6"},
		{model.Figure{Number: 4, Accidental: model.Sharp, AccidentalAfter: true}, "figbass4 figbassSharp"},
		// A stroke says what the sign would have: where the font cuts the
		// number with one, the sign is not written as well.
		{model.Figure{Number: 5, Accidental: model.Sharp, Stroke: 1}, "figbass5Raised1"},
		{model.Figure{Number: 7, Accidental: model.Flat, Stroke: -1}, "figbass7Diminished"},
		// And where it does not, the sign is what is left to say it with.
		{model.Figure{Number: 3, Accidental: model.Sharp, Stroke: 1}, "figbassSharp figbass3"},
		{model.Figure{Number: 9, Parens: true}, "figbassParensLeft figbass9 figbassParensRight"},
		// A row left empty, to keep the ones under it where they are.
		{model.Figure{}, ""},
	} {
		if got := names(c.f); got != c.want {
			t.Errorf("%+v is set as %q, want %q", c.f, got, c.want)
		}
	}
}

// figureOptions are the engraver's own, on one line of music.
func figureOptions() Options {
	opt := DefaultOptions()
	opt.Mode = Strip
	return opt
}
