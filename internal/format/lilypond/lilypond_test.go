/*
 * lilypond_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package lilypond

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stricaud/gscore/internal/model"
)

// What comes out has to be LilyPond, not something that looks like it. The
// test that matters is at the bottom: the real program is run over the real
// output and told to complain about everything, because "it compiles" is the
// only claim worth making about source.

func render(t *testing.T, s *model.Score) string {
	t.Helper()
	var b bytes.Buffer
	if err := Write(&b, s); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// tune builds a one-staff score from notes a test hands it.
func tune(time model.TimeSignature, bars ...[]model.Element) *model.Score {
	p := &model.Part{Name: "Flute", Clef: model.Treble, Time: time}
	for _, els := range bars {
		p.Measures = append(p.Measures, &model.Measure{
			Voices: []*model.Voice{{Elements: els}}, RightBarline: model.BarSingle,
		})
	}
	return &model.Score{
		Identity: model.Identity{Title: "A Tune", Composer: "Nobody"},
		Tempo:    model.Tempo{BPM: 120, Unit: model.Duration{Num: 1, Den: 4}},
		Parts:    []*model.Part{p},
	}
}

func note(step model.Step, octave int, d model.Duration) *model.Note {
	return &model.Note{Pitch: model.Pitch{Step: step, Octave: octave}, Dur: d}
}

var (
	whole    = model.Duration{Num: 1, Den: 1}
	half     = model.Duration{Num: 1, Den: 2}
	quarter  = model.Duration{Num: 1, Den: 4}
	eighth   = model.Duration{Num: 1, Den: 8}
	fourFour = model.TimeSignature{Beats: 4, BeatValue: 4}
)

func TestThePitchesAreSpelledTheWayLilyPondSpellsThem(t *testing.T) {
	for _, c := range []struct {
		p    model.Pitch
		want string
	}{
		{model.Pitch{Step: model.StepC, Octave: 4}, "c'"},
		{model.Pitch{Step: model.StepC, Octave: 3}, "c"},
		{model.Pitch{Step: model.StepC, Octave: 2}, "c,"},
		{model.Pitch{Step: model.StepC, Octave: 5}, "c''"},
		{model.Pitch{Step: model.StepF, Octave: 4, Alter: 1}, "fis'"},
		{model.Pitch{Step: model.StepB, Octave: 3, Alter: -1}, "bes"},
		{model.Pitch{Step: model.StepG, Octave: 4, Alter: 2}, "gisis'"},
		{model.Pitch{Step: model.StepA, Octave: 4, Alter: -2}, "aeses'"},
	} {
		if got := pitchName(c.p); got != c.want {
			t.Errorf("%v came out as %q, want %q", c.p, got, c.want)
		}
	}
}

func TestTheLengthsAreSpelledTheWayLilyPondSpellsThem(t *testing.T) {
	for _, c := range []struct {
		d    model.Duration
		want string
	}{
		{whole, "1"},
		{half, "2"},
		{quarter, "4"},
		{eighth, "8"},
		{model.Duration{Num: 3, Den: 8}, "4."},
		{model.Duration{Num: 7, Den: 16}, "4.."},
		{model.Duration{Num: 1, Den: 32}, "32"},
	} {
		if got := lilyDuration(c.d); got != c.want {
			t.Errorf("%v came out as %q, want %q", c.d, got, c.want)
		}
	}
}

func TestWhatIsWrittenOnANote(t *testing.T) {
	n := note(model.StepC, 4, quarter)
	n.TieStart = true
	n.SlurStart = 1
	n.AddArticulation(model.Staccato)
	n.AddArticulation(model.Mordent)
	n.Dynamic = model.Forte
	n.Hairpin = &model.Hairpin{Kind: model.Crescendo, Start: true}

	out := render(t, tune(fourFour, []model.Element{n,
		note(model.StepD, 4, quarter), note(model.StepE, 4, half)}))

	for _, want := range []string{"c'4", "~", "-.", "\\mordent", "\\f", "\\<", "("} {
		if !strings.Contains(out, want) {
			t.Errorf("the output does not carry %q:\n%s", want, out)
		}
	}
}

// A note that ends one slur and begins another is ")(", never "()" — which
// is a slur with nothing in it and will not compile.
func TestASlurClosesBeforeTheNextOpens(t *testing.T) {
	a := note(model.StepC, 4, quarter)
	a.SlurStart = 1
	b := note(model.StepD, 4, quarter)
	b.SlurStop, b.SlurStart = 1, 1
	c := note(model.StepE, 4, half)
	c.SlurStop = 1

	out := render(t, tune(fourFour, []model.Element{a, b, c}))
	if strings.Contains(out, "()") {
		t.Errorf("an empty slur was written:\n%s", out)
	}
	if !strings.Contains(out, ")(") {
		t.Errorf("the note that does both did not come out as \")(\":\n%s", out)
	}
}

// A slur the score never closed is ended by the writer, on the last note
// the voice holds: the file has to be valid whatever the model holds. It
// used to be ended on a line of its own after the music, which LilyPond
// reads as a slur attached to nothing and says so twice.
func TestAnUnclosedSlurIsClosed(t *testing.T) {
	a := note(model.StepC, 4, half)
	a.SlurStart = 1
	out := render(t, tune(fourFour,
		[]model.Element{a, note(model.StepD, 4, half)},
		[]model.Element{note(model.StepE, 4, whole)}))
	if !strings.Contains(out, "c'2( d'2 |") || !strings.Contains(out, "e'1) |") {
		t.Errorf("the open slur was not ended on the last note:\n%s", out)
	}
	if strings.Contains(out, "left open") || strings.Contains(out, "\n  )\n") {
		t.Errorf("a slur was closed on a line of its own:\n%s", out)
	}
	// One begun on the last note there is has nowhere to go, and is not
	// written at all.
	only := note(model.StepC, 4, whole)
	only.SlurStart = 1
	if out := render(t, tune(fourFour, []model.Element{only})); strings.Contains(out, "(") ||
		strings.Contains(out, ")") {
		t.Errorf("a slur with nothing under it was written:\n%s", out)
	}
}

// A stray close is dropped rather than written, for the same reason.
func TestAStraySlurCloseIsDropped(t *testing.T) {
	a := note(model.StepC, 4, whole)
	a.SlurStop = 1
	out := render(t, tune(fourFour, []model.Element{a}))
	if strings.Contains(out, "c'1)") {
		t.Errorf("a slur was closed that was never opened:\n%s", out)
	}
}

// Inside a tuplet a note is written as the value it stands in for.
func TestATupletIsOneGroupOfWrittenValues(t *testing.T) {
	var els []model.Element
	for i := 0; i < 3; i++ {
		n := note(model.Step(i), 4, model.Duration{Num: 1, Den: 6})
		n.Tuplet = &model.Tuplet{Actual: 3, Normal: 2, Start: i == 0, Stop: i == 2}
		els = append(els, n)
	}
	els = append(els, note(model.StepG, 4, half))

	out := render(t, tune(fourFour, els))
	if n := strings.Count(out, "\\tuplet 3/2 {"); n != 1 {
		t.Errorf("%d tuplet groups, want one around all three:\n%s", n, out)
	}
	// Three quarters in the time of two: written as quarters.
	if !strings.Contains(out, "\\tuplet 3/2 { c'4 d'4 e'4 }") {
		t.Errorf("the notes were not written as the values they stand in for:\n%s", out)
	}
}

func TestBothKindsOfTremolo(t *testing.T) {
	one := note(model.StepC, 4, whole)
	one.Tremolo = &model.Tremolo{Strokes: 3}
	if out := render(t, tune(fourFour, []model.Element{one})); !strings.Contains(out, "c'1:32") {
		t.Errorf("a one-note tremolo did not come out as a colon:\n%s", out)
	}

	a := note(model.StepC, 4, half)
	b := note(model.StepG, 4, half)
	a.Tremolo = &model.Tremolo{Strokes: 3, Start: true}
	b.Tremolo = &model.Tremolo{Strokes: 3, Stop: true}
	out := render(t, tune(fourFour, []model.Element{a, b}))
	if !strings.Contains(out, "\\repeat tremolo") {
		t.Errorf("a two-note tremolo did not come out as a repeat:\n%s", out)
	}
	// A bar of four beats is thirty-two thirty-seconds, so sixteen pairs.
	if !strings.Contains(out, "\\repeat tremolo 16 { c'32 g'32 }") {
		t.Errorf("the repeat does not add up:\n%s", out)
	}
}

// A transposing instrument is declared, so that LilyPond knows what the
// written pitches sound as.
func TestATransposingInstrumentSaysSo(t *testing.T) {
	s := tune(fourFour, []model.Element{note(model.StepC, 4, whole)})
	s.Parts[0].Name = "Clarinet in B flat"
	s.Parts[0].Transpose = model.Transposition{Diatonic: -1, Chromatic: -2}
	out := render(t, s)
	if !strings.Contains(out, "\\transposition bes") {
		t.Errorf("the transposition is missing or misspelled:\n%s", out)
	}
}

// A staff with no chord symbols gets no chord context. An empty one prints
// "N.C." over every bar of it.
func TestAStaffWithNoChordsGetsNoChordNames(t *testing.T) {
	out := render(t, tune(fourFour, []model.Element{note(model.StepC, 4, whole)}))
	if strings.Contains(out, "ChordNames") {
		t.Errorf("a chord context was made for a staff with no chords:\n%s", out)
	}

	n := note(model.StepC, 4, whole)
	n.Chord = &model.ChordSymbol{Root: "C", Quality: "m7"}
	out = render(t, tune(fourFour, []model.Element{n}))
	if !strings.Contains(out, "ChordNames") || !strings.Contains(out, "c':m7") {
		t.Errorf("the chord symbol did not come out:\n%s", out)
	}
}

// A piece that begins mid-bar says so, or every bar line after it is wrong.
func TestAPickupIsDeclared(t *testing.T) {
	s := tune(fourFour,
		[]model.Element{note(model.StepC, 4, quarter)},
		[]model.Element{note(model.StepD, 4, whole)})
	if out := render(t, s); !strings.Contains(out, "\\partial 4") {
		t.Errorf("the pickup was not declared:\n%s", out)
	}
}

// And a short bar in the middle — the half bar either side of a repeat —
// says how long it is, or the bar line lands by arithmetic somewhere else.
func TestAnIrregularBarSaysHowLongItIs(t *testing.T) {
	s := tune(fourFour,
		[]model.Element{note(model.StepC, 4, whole)},
		[]model.Element{note(model.StepD, 4, half)},
		[]model.Element{note(model.StepE, 4, whole)})
	out := render(t, s)
	if !strings.Contains(out, "measureLength = #1/2") {
		t.Errorf("the short bar did not say so:\n%s", out)
	}
	if !strings.Contains(out, "measureLength = #1/1") {
		t.Errorf("the bar after it did not say it was back to normal:\n%s", out)
	}
}

/*
 * The one that counts
 */

// lilypondAt is the program itself, where it is installed.
func lilypondAt(t *testing.T) string {
	t.Helper()
	path, err := exec.LookPath("lilypond")
	if err != nil {
		t.Skip("LilyPond is not installed, so this cannot be checked")
	}
	return path
}

// compiles runs LilyPond over the source and fails on anything it says.
func compiles(t *testing.T, src string) {
	t.Helper()
	bin := lilypondAt(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "score.ly")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-dno-point-and-click", "-o",
		filepath.Join(dir, "out"), file)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("LilyPond would not read it: %v\n%s\n--- source ---\n%s",
			err, out, src)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(strings.ToLower(line), "warning") {
			continue
		}
		// More than fifteen staves is more than there are MIDI channels,
		// which is a fact about MIDI and not about the file.
		if strings.Contains(line, "MIDI channel") ||
			strings.Contains(line, "remapping modulo") {
			continue
		}
		t.Errorf("LilyPond complained: %s\n--- source ---\n%s", line, src)
	}
}

// TestLilyPondReadsWhatWeWrite puts a score carrying one of everything
// through the real program.
func TestLilyPondReadsWhatWeWrite(t *testing.T) {
	compiles(t, render(t, everything()))
}

// everything is a score using as much of the model as LilyPond can say, so
// that the compile is a real test rather than a test of four notes.
func everything() *model.Score {
	p := &model.Part{Name: "Clarinet in B flat", Clef: model.Treble,
		Time: fourFour, Key: model.KeySignature{Fifths: -3},
		Transpose: model.Transposition{Diatonic: -1, Chromatic: -2}}

	bar := func(els ...model.Element) *model.Measure {
		return &model.Measure{Voices: []*model.Voice{{Elements: els}},
			RightBarline: model.BarSingle}
	}

	// Ties, slurs, articulations, ornaments, a dynamic and a hairpin.
	a := note(model.StepC, 4, quarter)
	a.TieStart, a.SlurStart, a.Dynamic = true, 1, model.Piano
	a.Hairpin = &model.Hairpin{Kind: model.Crescendo, Start: true}
	a.AddArticulation(model.Staccato)
	b := note(model.StepC, 4, quarter)
	b.TieStop = true
	b.AddArticulation(model.Mordent)
	c := note(model.StepE, 4, quarter)
	c.AddArticulation(model.Accent)
	c.Trill = &model.Trill{Start: true, Stop: true}
	d := note(model.StepG, 4, quarter)
	d.SlurStop = 1
	d.Hairpin = &model.Hairpin{Stop: true}
	d.Chord = &model.ChordSymbol{Root: "G", Quality: "7"}
	d.Lyrics = []model.Lyric{{Text: "sing", Verse: 1}}

	// A tuplet.
	var trip []model.Element
	for i := 0; i < 3; i++ {
		n := note(model.Step(i), 4, model.Duration{Num: 1, Den: 6})
		n.Tuplet = &model.Tuplet{Actual: 3, Normal: 2, Start: i == 0, Stop: i == 2}
		trip = append(trip, n)
	}
	trip = append(trip, note(model.StepA, 4, half))

	// Both tremolos, a chord, a rest and some grace notes.
	one := note(model.StepD, 4, half)
	one.Tremolo = &model.Tremolo{Strokes: 2}
	ta := note(model.StepF, 4, quarter)
	tb := note(model.StepA, 4, quarter)
	ta.Tremolo = &model.Tremolo{Strokes: 3, Start: true}
	tb.Tremolo = &model.Tremolo{Strokes: 3, Stop: true}

	ch := &model.Chord{Dur: half, Notes: []*model.Note{
		note(model.StepC, 4, half),
		note(model.StepE, 4, half),
		note(model.StepG, 4, half),
	}}
	gr := note(model.StepB, 3, half)
	gr.Grace = &model.GraceGroup{Slashed: true, Notes: []*model.Note{
		note(model.StepA, 3, eighth),
	}}
	rest := &model.Rest{Dur: half}
	oct := note(model.StepC, 5, half)
	oct.Octave = &model.OctaveShift{Amount: 1, Start: true}
	oct2 := note(model.StepD, 5, half)
	oct2.Octave = &model.OctaveShift{Amount: 1, Stop: true}
	oct2.Texts = []model.TextMark{{Text: "rit.", Placement: model.PlacementAbove}}

	p.Measures = append(p.Measures,
		bar(a, b, c, d),
		bar(trip...),
		bar(one, ta, tb),
		bar(ch, gr),
		bar(rest, oct),
		bar(oct2, note(model.StepE, 5, half)),
	)
	p.Measures[1].Marker = "A"
	p.Measures[2].RightBarline = model.BarRepeatEnd
	p.Measures[3].Ending = &model.Ending{Numbers: []int{1}, Start: true}
	p.Measures[3].RightBarline = model.BarRepeatEnd
	p.Measures[4].Ending = &model.Ending{Numbers: []int{2}, Start: true, Stop: true}
	p.Measures[5].Key = &model.KeySignature{Fifths: 2}
	p.Measures[5].Time = &model.TimeSignature{Beats: 4, BeatValue: 4}

	// A second staff, so the score block is the parallel kind.
	q := &model.Part{Name: "Cello", Clef: model.Bass, Time: fourFour}
	for range p.Measures {
		q.Measures = append(q.Measures, bar(note(model.StepC, 3, whole)))
	}

	s := &model.Score{
		Identity: model.Identity{Title: "One of Everything",
			Subtitle: "a test", Composer: "gscore"},
		Tempo: model.Tempo{BPM: 96, Unit: quarter},
		Parts: []*model.Part{p, q},
	}
	s.Normalise()
	return s
}

// And an empty score is still a file LilyPond will read.
func TestAnEmptyScoreStillCompiles(t *testing.T) {
	s := &model.Score{
		Tempo: model.Tempo{BPM: 120, Unit: quarter},
		Parts: []*model.Part{{Name: "Staff", Clef: model.Treble, Time: fourFour,
			Measures: []*model.Measure{{Voices: []*model.Voice{{}}}}}},
	}
	compiles(t, render(t, s))
}

// A name is shortened by letters, not by bytes.
//
// Reported from the flute solo: exporting a part called "Flöte" wrote a
// short name of "Fl" and the first half of an o-umlaut, and LilyPond
// stopped on the file with "input locale conversion error" — the bytes it
// choked on were F, l, 0xC3, full stop. Any name with an accent in it did
// it, which is most names outside English.
func TestAShortNameIsCutByLettersNotBytes(t *testing.T) {
	for _, c := range []struct{ name, want string }{
		{"Flöte", "Flö."},
		{"Fløyte", "Flø."},
		{"Clarinet", "Cla."},
		{"Alto Sax", "As"},
		{"Flûte traversière", "Ft"},
		{"Horn", "Horn"},
		{"Übung", "Übu."}, // five letters, so it does shorten
	} {
		got := shortName(c.name)
		if got != c.want {
			t.Errorf("%q came out as %q, want %q", c.name, got, c.want)
		}
		if !utf8.ValidString(got) {
			t.Errorf("%q came out as bytes that are not text: %q", c.name, got)
		}
	}
}

// A rehearsal mark is written as the letter it is called, not as the text
// the bar holds.
//
// A mark in the sequence is kept as a place and the letter is derived from
// where it falls, which is what renames B to C when one is put in before
// it. The bar itself holds nothing, so writing what the bar said wrote
// nothing at all, and a score whose marks were all made as "the next one"
// exported to LilyPond with none of them. The .gscore format lost the same
// marks the same way; this is the other door.
func TestTheRehearsalMarksAreWrittenWithTheirLetters(t *testing.T) {
	s := tune(fourFour,
		[]model.Element{note(model.StepC, 4, whole)},
		[]model.Element{note(model.StepD, 4, whole)},
		[]model.Element{note(model.StepE, 4, whole)},
		[]model.Element{note(model.StepF, 4, whole)},
	)
	// Two places in the sequence, and one mark written out as itself —
	// which is left alone by the sequence and does not advance it.
	s.SetMarker(1, "", true)
	s.SetMarker(2, "Verse", false)
	s.SetMarker(3, "", true)

	src := render(t, s)
	for _, want := range []string{
		`\mark \markup { \box "A" }`,
		`\mark \markup { \box "Verse" }`,
		`\mark \markup { \box "B" }`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("the file does not say %s:\n%s", want, src)
		}
	}
	compiles(t, src)
}

// The marks are on every staff, because that is what a rehearsal mark is,
// and LilyPond draws one of them: \mark belongs to the score and not to the
// line of it that carries the command. So a two-staff score says it twice
// and prints it once, which is what it did before the letters were derived
// and is checked here because that is the thing a change of this kind can
// quietly break.
func TestAMarkOnEveryStaffIsStillOneMark(t *testing.T) {
	s := tune(fourFour, []model.Element{note(model.StepC, 4, whole)})
	s.Parts = append(s.Parts, &model.Part{
		Name: "Cello", Clef: model.Bass, Time: fourFour,
		Measures: []*model.Measure{{
			Voices:       []*model.Voice{{Elements: []model.Element{note(model.StepC, 3, whole)}}},
			RightBarline: model.BarSingle,
		}},
	})
	s.SetMarker(0, "", true)

	src := render(t, s)
	if n := strings.Count(src, `\box "A"`); n != 2 {
		t.Errorf("the letter is written %d times, want once a staff", n)
	}
	compiles(t, src)
}

/*
 * Staves that disagree, and voices that stop
 *
 * All of it from one score: the first movement of Beethoven's opus 111 as a
 * page reader left it, which LilyPond drew with three pages running off
 * the paper and six complaints.
 */

// twoStaves is a score of two staves from the bars of each, a bar being
// its voices.
func twoStaves(upper, lower [][][]model.Element) *model.Score {
	staff := func(name string, clef model.Clef, bars [][][]model.Element) *model.Part {
		p := &model.Part{Name: name, Clef: clef, Time: fourFour}
		for _, voices := range bars {
			m := &model.Measure{RightBarline: model.BarSingle}
			for _, els := range voices {
				m.Voices = append(m.Voices, &model.Voice{Elements: els})
			}
			p.Measures = append(p.Measures, m)
		}
		return p
	}
	return &model.Score{
		Identity: model.Identity{Title: "Two staves"},
		Tempo:    model.Tempo{BPM: 60, Unit: quarter},
		Parts:    []*model.Part{staff("right", model.Treble, upper), staff("left", model.Bass, lower)},
	}
}

func notes(step model.Step, octave int, d model.Duration, n int) []model.Element {
	var out []model.Element
	for i := 0; i < n; i++ {
		out = append(out, note(step, octave, d))
	}
	return out
}

// staffOf is one staff's music out of a file: from "name = {" to its "}".
func staffOf(t *testing.T, out, name string) string {
	t.Helper()
	at := strings.Index(out, "\n"+name+" = {")
	if at < 0 {
		t.Fatalf("there is no staff called %s:\n%s", name, out)
	}
	rest := out[at:]
	return rest[:strings.Index(rest, "\n}")]
}

// A bar is as long as the staff that makes it longest, on every staff. One
// sixteenth in the right hand over sixteen in the left was written as a
// sixteenth-long bar on one staff and a whole bar on the other: the right
// hand ran fifteen sixteenths ahead to the end of the piece, no bar line
// of one staff stood over one of the other, and LilyPond, which breaks a
// line only where they do, ran the music off the page.
func TestABarIsAsLongOnEveryStaff(t *testing.T) {
	sixteenth := model.Duration{Num: 1, Den: 16}
	s := twoStaves(
		[][][]model.Element{
			{{note(model.StepC, 5, whole)}},
			{{note(model.StepG, 4, sixteenth)}},
			{{note(model.StepC, 5, whole)}},
			{}, // nothing at all, under five sixteenths
			{{note(model.StepC, 5, whole)}},
		},
		[][][]model.Element{
			{{note(model.StepC, 3, whole)}},
			{notes(model.StepG, 2, sixteenth, 16)},
			{{note(model.StepC, 3, whole)}},
			{notes(model.StepG, 2, sixteenth, 5)},
			{{note(model.StepC, 3, whole)}},
		})
	out := render(t, s)
	right, left := staffOf(t, out, "right"), staffOf(t, out, "left")

	// The short staff is carried to the end of the bar with rests that are
	// not drawn, and nobody is told the bar is a sixteenth long.
	if !strings.Contains(right, "g'16 s2 s4 s8 s16 |  % 2") {
		t.Errorf("the right hand's sixteenth was not carried to the end of the bar:\n%s", right)
	}
	if strings.Contains(out, "measureLength = #1/16") {
		t.Errorf("a bar the left hand fills was called a sixteenth long:\n%s", out)
	}
	// A bar that is irregular is irregular on both staves, and a staff with
	// nothing in it rests for as long as the bar is, not as long as the meter.
	for name, staff := range map[string]string{"right": right, "left": left} {
		if strings.Count(staff, "measureLength = #5/16") != 1 || strings.Count(staff, "measureLength = #1/1") != 1 {
			t.Errorf("the %s hand does not say the fourth bar is five sixteenths, and the fifth a whole one:\n%s", name, staff)
		}
	}
	if !strings.Contains(right, "R1*5/16 |  % 4") {
		t.Errorf("the empty bar does not rest for five sixteenths:\n%s", right)
	}
	compiles(t, out)
}

// An upbeat is measured on every staff as well.
func TestAnUpbeatIsTheSameOnEveryStaff(t *testing.T) {
	s := twoStaves(
		[][][]model.Element{{{note(model.StepG, 4, eighth)}}, {{note(model.StepC, 5, whole)}}},
		[][][]model.Element{{{note(model.StepG, 2, quarter)}}, {{note(model.StepC, 3, whole)}}})
	out := render(t, s)
	if strings.Count(out, "\\partial 4") != 2 || strings.Contains(out, "\\partial 8") {
		t.Errorf("the two staves do not begin with the same upbeat:\n%s", out)
	}
	if !strings.Contains(staffOf(t, out, "right"), "g'8 s8 |  % 1") {
		t.Errorf("the shorter upbeat was not filled out:\n%s", out)
	}
	compiles(t, out)
}

// What a voice has open when it stops is ended on its last note. LilyPond
// draws a slur, a hairpin and a trill's line inside the voice they began
// in, and the second voice of one bar is gone in a bar written for one.
func TestWhatAVoiceLeavesOpenEndsWithIt(t *testing.T) {
	slurred := note(model.StepG, 3, half)
	slurred.SlurStart = 1
	swell := note(model.StepE, 4, half)
	swell.Hairpin = &model.Hairpin{Start: true, Kind: model.Crescendo}
	lower := func(first *model.Note) []model.Element {
		return []model.Element{first, note(model.StepA, 3, half)}
	}
	s := tune(fourFour, nil, nil, nil, nil)
	bars := s.Parts[0].Measures
	bars[0].Voices = []*model.Voice{
		{Elements: []model.Element{note(model.StepC, 5, whole)}}, {Elements: lower(slurred)}}
	bars[1].Voices = []*model.Voice{{Elements: []model.Element{note(model.StepD, 5, whole)}}}
	bars[2].Voices = []*model.Voice{
		{Elements: []model.Element{note(model.StepC, 5, whole)}}, {Elements: lower(swell)}}
	stop := note(model.StepE, 5, whole)
	stop.SlurStop = 1
	stop.Hairpin = &model.Hairpin{Stop: true}
	bars[3].Voices = []*model.Voice{{Elements: []model.Element{stop}}}

	out := render(t, s)
	if !strings.Contains(out, "{ g2( a2) }") {
		t.Errorf("the slur begun in the second voice was not ended in it:\n%s", out)
	}
	if !strings.Contains(out, "{ e'2\\< a2\\! }") {
		t.Errorf("the crescendo begun in the second voice was not ended in it:\n%s", out)
	}
	// And the end the score has, in a voice where nothing is open, is not
	// written: a slur cannot end where it never began.
	if strings.Contains(out, "e''1)") || strings.Contains(out, "\n  )") {
		t.Errorf("a slur was ended in a voice it did not begin in:\n%s", out)
	}
	compiles(t, out)
}

// The same voice in the next bar is the same voice: a slur over a bar line
// between two bars of two voices is one slur, as it always was.
func TestASlurGoesOnWhereItsVoiceDoes(t *testing.T) {
	a := note(model.StepG, 3, whole)
	a.SlurStart = 1
	b := note(model.StepA, 3, whole)
	b.SlurStop = 1
	s := tune(fourFour, nil, nil)
	bars := s.Parts[0].Measures
	bars[0].Voices = []*model.Voice{{Elements: []model.Element{note(model.StepC, 5, whole)}}, {Elements: []model.Element{a}}}
	bars[1].Voices = []*model.Voice{{Elements: []model.Element{note(model.StepD, 5, whole)}}, {Elements: []model.Element{b}}}
	out := render(t, s)
	if !strings.Contains(out, "{ g1( }") || !strings.Contains(out, "{ a1) }") {
		t.Errorf("a slur across two bars of the same voice was cut:\n%s", out)
	}
	compiles(t, out)
}

// A trill's line that would have to be stopped in another voice is the
// sign alone. Begun in a bar of one voice and stopped in the upper voice
// of the next, it was never stopped at all and ran to the end of the piece.
func TestATrillThatCannotBeStoppedIsTheSign(t *testing.T) {
	tr := note(model.StepE, 3, half)
	tr.Trill = &model.Trill{Start: true}
	end := note(model.StepF, 2, half)
	end.Trill = &model.Trill{Stop: true}
	s := tune(fourFour, []model.Element{note(model.StepF, 3, half), tr}, nil)
	s.Parts[0].Measures[1].Voices = []*model.Voice{
		{Elements: []model.Element{end, note(model.StepE, 2, half)}},
		{Elements: []model.Element{note(model.StepF, 3, whole)}}}
	out := render(t, s)
	if !strings.Contains(out, "e2\\trill |") || strings.Contains(out, "TrillSpan") {
		t.Errorf("the trill was not written as the sign alone:\n%s", out)
	}
	compiles(t, out)
}

// A bar whose first voice holds nothing still has the music of the others.
// It was written as a bar of rest, and a bar of sixteenths was lost.
func TestABarWithAnEmptyFirstVoiceKeepsItsMusic(t *testing.T) {
	s := tune(fourFour, nil)
	s.Parts[0].Measures[0].Voices = []*model.Voice{{}, {Elements: notes(model.StepG, 4, quarter, 4)}}
	out := render(t, s)
	if !strings.Contains(out, "g'4 g'4 g'4 g'4") || strings.Contains(out, "R1") {
		t.Errorf("the second voice's bar was written as a rest:\n%s", out)
	}
	compiles(t, out)
}

/*
 * What a score holds that the file did not say
 *
 * Found by going down everything a note and a bar can carry and asking, of
 * each, where it went: a change of clef most of all, which put every note
 * after it on the wrong lines.
 */

// A clef that changes — at the head of a bar or in the middle of one — is
// written where it changes, and only there.
func TestAChangeOfClefIsWritten(t *testing.T) {
	inBass := note(model.StepC, 3, half)
	bass, treble := model.Bass, model.Treble
	inBass.Clef = &bass
	s := tune(fourFour,
		[]model.Element{note(model.StepC, 5, half), inBass},
		[]model.Element{note(model.StepD, 3, whole)},
		[]model.Element{note(model.StepC, 5, whole)},
		[]model.Element{note(model.StepD, 5, whole)})
	bars := s.Parts[0].Measures
	bars[1].Clef = &bass // said again at the bar: no change, nothing written
	bars[2].Clef = &treble

	out := render(t, s)
	if !strings.Contains(out, `c''2 \clef bass c2 |  % 1`) {
		t.Errorf("the clef changed in the middle of bar one was not written there:\n%s", out)
	}
	if !strings.Contains(out, `\clef treble c''1 |  % 3`) {
		t.Errorf("the clef bar three opens in was not written:\n%s", out)
	}
	if n := strings.Count(out, `\clef`); n != 3 {
		t.Errorf("%d clefs written, want the staff's own and the two changes:\n%s", n, out)
	}
	compiles(t, out)
}

// And a key that changes at a note, in the middle of its bar.
func TestAKeyThatChangesInsideABarIsWritten(t *testing.T) {
	turn := note(model.StepE, 4, half)
	turn.Key = &model.KeySignature{Fifths: 3}
	out := render(t, tune(fourFour, []model.Element{note(model.StepC, 4, half), turn}))
	if !strings.Contains(out, `c'2 \key a \major e'2`) {
		t.Errorf("the key that changes at the second note was not written there:\n%s", out)
	}
	compiles(t, out)
}

// The staves of one instrument are joined by a brace and named once; a
// family is bracketed; and a group that only half overlaps another, which
// nested brackets cannot say, leaves its staves as they are.
func TestStavesAreJoinedAsTheScoreJoinsThem(t *testing.T) {
	s := tune(fourFour, []model.Element{note(model.StepC, 5, whole)})
	first := s.Parts[0]
	for _, name := range []string{"Oboe", "Right", "Left", "Soprano", "Alto"} {
		p := *first
		p.Name = name
		s.Parts = append(s.Parts, &p)
	}
	// Flute and oboe bracketed, a piano, a choir whose barlines stop at
	// each staff, and a group that straddles the piano and the choir.
	s.Groups = []model.StaffGroup{
		{First: 0, Last: 1, Symbol: model.GroupBracket, Barlines: true},
		{First: 2, Last: 3, Symbol: model.GroupBrace, Barlines: true, Name: "Piano"},
		{First: 4, Last: 5, Symbol: model.GroupBracket},
		{First: 3, Last: 4, Symbol: model.GroupBracket},
	}
	out := render(t, s)
	for _, want := range []string{
		`\new StaffGroup <<`,
		`\new PianoStaff \with { instrumentName = "Piano" shortInstrumentName = "Pia." } <<`,
		`\new ChoirStaff <<`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the file does not say %s:\n%s", want, out)
		}
	}
	// The piano is named beside its brace and not again on each staff.
	if strings.Contains(out, `instrumentName = "Right"`) || strings.Contains(out, `instrumentName = "Left"`) {
		t.Errorf("the piano's staves are named as well as the piano:\n%s", out)
	}
	if n := strings.Count(out, `\new Staff `); n != 6 {
		t.Errorf("%d staves written, want six:\n%s", n, out)
	}
	if n := strings.Count(out, "Group <<") + strings.Count(out, "ChoirStaff <<") + strings.Count(out, "PianoStaff \\with"); n != 3 {
		t.Errorf("%d groups written, want three: the straddling one cannot be said:\n%s", n, out)
	}
	compiles(t, out)
}

// A beam written by hand is written; one the marks only half say is left
// to the metre.
func TestABeamWrittenByHandIsWritten(t *testing.T) {
	e8 := func(step model.Step, beam model.Beam) *model.Note {
		n := note(step, 4, eighth)
		n.Beam = beam
		return n
	}
	out := render(t, tune(fourFour,
		// Two and two where the metre would give four; then three carried
		// on with nothing to open them, which is a group all the same; and
		// one kept off every beam.
		[]model.Element{
			e8(model.StepC, model.BeamStart), e8(model.StepD, model.BeamStop),
			e8(model.StepE, model.BeamStart), e8(model.StepF, model.BeamStop),
			e8(model.StepG, model.BeamContinue), e8(model.StepA, model.BeamContinue),
			e8(model.StepB, model.BeamContinue), e8(model.StepC, model.BeamNone)},
		// What cannot be a beam: one note alone, a beam over a rest, a
		// quarter in the middle of one.
		[]model.Element{
			e8(model.StepC, model.BeamStart), &model.Rest{Dur: eighth},
			e8(model.StepD, model.BeamContinue), note(model.StepE, 4, quarter),
			e8(model.StepF, model.BeamStop), &model.Rest{Dur: eighth}, &model.Rest{Dur: quarter}}))
	if !strings.Contains(out, "c'8[ d'8] e'8[ f'8] g'8[ a'8 b'8] c'8\\noBeam |  % 1") {
		t.Errorf("the beams of bar one were not written as they were made:\n%s", out)
	}
	two := out[strings.Index(out, "% 1"):]
	if strings.Contains(two[:strings.Index(two, "% 2")], "[") {
		t.Errorf("half a beam was written in bar two:\n%s", out)
	}
	compiles(t, out)
}

// The rest of what a note carries.
func TestWhatElseANoteCarries(t *testing.T) {
	rolled := &model.Chord{Dur: quarter, Notes: []*model.Note{
		note(model.StepC, 4, quarter), note(model.StepE, 4, quarter), note(model.StepG, 4, quarter)}}
	rolled.Arpeggio = &model.Arpeggio{}
	rolled.Fingering = []string{"1", "3", "5"}
	down := &model.Chord{Dur: quarter, Notes: []*model.Note{
		note(model.StepD, 4, quarter), note(model.StepF, 4, quarter)}}
	down.Arpeggio = &model.Arpeggio{Down: true}
	breath := note(model.StepE, 4, quarter)
	breath.Break = model.BreathComma
	breath.Fingering = []string{"1-2"}
	slide := note(model.StepG, 4, quarter)
	slide.Glissando = &model.Glissando{Start: true}

	pressed := note(model.StepC, 4, quarter)
	pressed.Pedal = &model.PedalMark{Start: true}
	changed := note(model.StepD, 4, quarter)
	changed.Pedal = &model.PedalMark{Change: true}
	lifted := note(model.StepE, 4, quarter)
	lifted.Pedal = &model.PedalMark{Stop: true}
	again := note(model.StepF, 4, quarter)
	again.Pedal = &model.PedalMark{Stop: true} // lifted twice: the second is nothing
	again.Dynamic, again.DynamicText = model.Forte, "più f"

	// A glissando from the last note there is has nowhere to go.
	nowhere := note(model.StepC, 5, whole)
	nowhere.Glissando = &model.Glissando{Start: true}

	s := tune(fourFour,
		[]model.Element{rolled, down, breath, slide},
		[]model.Element{pressed, changed, lifted, again},
		[]model.Element{nowhere})
	s.Parts[0].Measures[2].SystemBreak = true
	s.Identity.Arranger, s.Identity.Lyricist = "Somebody", "Somebody Else"

	out := render(t, s)
	for _, want := range []string{
		`<c' e' g'>4-1-3-5\arpeggio`,
		`\arpeggioArrowDown <d' f'>4\arpeggio \arpeggioNormal`,
		`e'4-\finger "1-2" \breathe`,
		`g'4\glissando |  % 1`,
		`c'4\sustainOn d'4\sustainOff\sustainOn e'4\sustainOff`,
		`f'4_\markup { \italic "più f" } |  % 2`,
		`\break c''1 |  % 3`,
		`arranger = "Somebody"`,
		`poet = "Somebody Else"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the file does not say %s:\n%s", want, out)
		}
	}
	if strings.Count(out, `\glissando`) != 1 || strings.Count(out, `\sustainOff`) != 2 {
		t.Errorf("a glissando to nowhere or a pedal lifted twice was written:\n%s", out)
	}
	compiles(t, out)
}

// A pedal pressed and never lifted is still a file LilyPond reads.
func TestAPedalNeverLiftedStillCompiles(t *testing.T) {
	pressed := note(model.StepC, 4, whole)
	pressed.Pedal = &model.PedalMark{Start: true}
	compiles(t, render(t, tune(fourFour, []model.Element{pressed}, []model.Element{note(model.StepD, 4, whole)})))
}
