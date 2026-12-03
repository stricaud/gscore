/*
 * transpose_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package musicxml

import (
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

/*
 * Transposing instruments.
 *
 * MusicXML writes a transposing part the way its player reads it and says
 * with <transpose> how far that is from what is heard. gscore keeps a staff
 * the same way — written pitches, and the interval on the part — so the
 * notes come across untouched and the interval is the whole of the work.
 *
 * It was not read at all. An alto saxophone added to "Black and Tan
 * Fantasy" in its own key played a major sixth above everything else, and
 * the only way to get a part that sounded right was to write it at concert
 * pitch, which is not a part a saxophonist can play from.
 */

// read imports a whole document, for the tests that need a part list of
// their own. What the reader had to say about the file comes back with it.
func read(t *testing.T, partList, parts string) (*model.Score, []string) {
	t.Helper()
	doc := `<?xml version="1.0"?>
<score-partwise version="4.0">
  <part-list>` + partList + `</part-list>` + parts + `
</score-partwise>`
	s, err := importer{}.Import(strings.NewReader(doc))
	if err == nil {
		return s, nil
	}
	pe, ok := err.(*PartialError)
	if !ok {
		t.Fatalf("reading: %v", err)
	}
	return s, pe.Details()
}

// transposedBar is one bar holding one written A, on a staff that sounds
// as the <transpose> given says.
func transposedBar(transpose string) string {
	return `
  <measure number="1">
    <attributes>
      <divisions>1</divisions>
      <key><fifths>3</fifths></key>
      <clef><sign>G</sign><line>2</line></clef>` + transpose + `
    </attributes>
    <note><pitch><step>A</step><octave>4</octave></pitch>
      <duration>4</duration><type>whole</type></note>
  </measure>`
}

func firstNote(t *testing.T, p *model.Part) *model.Note {
	t.Helper()
	els := p.Measures[0].Voices[0].Elements
	if len(els) == 0 {
		t.Fatal("the first bar is empty")
	}
	n, ok := els[0].(*model.Note)
	if !ok {
		t.Fatalf("the first element is %T, want a note", els[0])
	}
	return n
}

func TestATransposingStaffSoundsWhereTheFileSaysItDoes(t *testing.T) {
	for _, c := range []struct {
		name      string
		transpose string
		want      model.Transposition
		heard     int // what the written A above middle C sounds as
	}{
		{"alto saxophone",
			`<transpose><diatonic>-5</diatonic><chromatic>-9</chromatic></transpose>`,
			model.Transposition{Diatonic: -5, Chromatic: -9}, 60},
		{"trumpet in B flat",
			`<transpose><diatonic>-1</diatonic><chromatic>-2</chromatic></transpose>`,
			model.Transposition{Diatonic: -1, Chromatic: -2}, 67},
		{"baritone saxophone",
			`<transpose><diatonic>-5</diatonic><chromatic>-9</chromatic>
			   <octave-change>-1</octave-change></transpose>`,
			model.Transposition{Diatonic: -5, Chromatic: -9, OctaveChange: -1}, 48},
		{"piccolo",
			`<transpose><diatonic>0</diatonic><chromatic>0</chromatic>
			   <octave-change>1</octave-change></transpose>`,
			model.Transposition{OctaveChange: 1}, 81},
		{"clarinet in E flat",
			`<transpose><diatonic>2</diatonic><chromatic>3</chromatic></transpose>`,
			model.Transposition{Diatonic: 2, Chromatic: 3}, 72},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := score(t, transposedBar(c.transpose)).Parts[0]
			if p.Transpose != c.want {
				t.Errorf("the staff transposes by %+v, want %+v", p.Transpose, c.want)
			}
			n := firstNote(t, p)
			if want := (model.Pitch{Step: model.StepA, Octave: 4}); n.Pitch != want {
				t.Errorf("the note is written %v, want %v: the file holds what "+
					"the player reads and so does gscore, so it must not move",
					n.Pitch, want)
			}
			if got := p.Transpose.Apply(n.Pitch).MIDI(); got != c.heard {
				t.Errorf("the written A sounds as key %d, want %d", got, c.heard)
			}
			if p.Key.Fifths != 3 {
				t.Errorf("the staff is in %d sharps, want the 3 it is written in",
					p.Key.Fifths)
			}
		})
	}
}

func TestAStaffWithNoTranspositionSoundsAsWritten(t *testing.T) {
	p := score(t, transposedBar("")).Parts[0]
	if !p.Transpose.IsZero() {
		t.Errorf("the staff transposes by %+v; the file gave it nothing", p.Transpose)
	}
}

// A file restates what a staff is at the head of every system, and saying
// the same thing twice is not a change.
func TestATranspositionSaidAgainIsNotAChange(t *testing.T) {
	alto := `<transpose><diatonic>-5</diatonic><chromatic>-9</chromatic></transpose>`
	again := `
  <measure number="2">
    <attributes>` + alto + `</attributes>
    <note><pitch><step>A</step><octave>4</octave></pitch>
      <duration>4</duration><type>whole</type></note>
  </measure>`
	s, said := read(t,
		`<score-part id="P1"><part-name>Alto Sax</part-name></score-part>`,
		`<part id="P1">`+transposedBar(alto)+again+`</part>`)
	if len(said) != 0 {
		t.Errorf("the reader complained about a file with nothing wrong in it: %q", said)
	}
	if want := (model.Transposition{Diatonic: -5, Chromatic: -9}); s.Parts[0].Transpose != want {
		t.Errorf("the staff transposes by %+v, want %+v", s.Parts[0].Transpose, want)
	}
}

// gscore gives a staff one transposition. A player who changes instrument
// partway through is kept in the first, and that is said rather than left
// to be found by ear.
func TestAChangeOfTranspositionIsReportedAndTheFirstKept(t *testing.T) {
	inBFlat := `<transpose><diatonic>-1</diatonic><chromatic>-2</chromatic></transpose>`
	inA := `
  <measure number="2">
    <attributes>
      <transpose><diatonic>-2</diatonic><chromatic>-3</chromatic></transpose>
    </attributes>
    <note><pitch><step>A</step><octave>4</octave></pitch>
      <duration>4</duration><type>whole</type></note>
  </measure>`
	s, said := read(t,
		`<score-part id="P1"><part-name>Clarinet</part-name></score-part>`,
		`<part id="P1">`+transposedBar(inBFlat)+inA+`</part>`)
	if want := (model.Transposition{Diatonic: -1, Chromatic: -2}); s.Parts[0].Transpose != want {
		t.Errorf("the staff transposes by %+v, want the %+v it starts in",
			s.Parts[0].Transpose, want)
	}
	if len(said) != 1 || !strings.Contains(said[0], "bar 2") {
		t.Errorf("the reader said %q; it should say the staff changes "+
			"transposition in bar 2", said)
	}
}

// Each staff of a part may sound differently, and the file numbers them.
func TestATranspositionBelongsToTheStaffItNames(t *testing.T) {
	bar := `
  <measure number="1">
    <attributes>
      <divisions>1</divisions>
      <staves>2</staves>
      <clef number="1"><sign>G</sign><line>2</line></clef>
      <clef number="2"><sign>F</sign><line>4</line></clef>
      <transpose number="2"><diatonic>0</diatonic><chromatic>0</chromatic>
        <octave-change>-1</octave-change></transpose>
    </attributes>
    <note><pitch><step>C</step><octave>5</octave></pitch>
      <duration>4</duration><type>whole</type><staff>1</staff></note>
    <backup><duration>4</duration></backup>
    <note><pitch><step>C</step><octave>3</octave></pitch>
      <duration>4</duration><type>whole</type><staff>2</staff></note>
  </measure>`
	s := score(t, bar)
	if len(s.Parts) != 2 {
		t.Fatalf("%d staves read, want 2", len(s.Parts))
	}
	if !s.Parts[0].Transpose.IsZero() {
		t.Errorf("the upper staff transposes by %+v; only the lower was "+
			"given anything", s.Parts[0].Transpose)
	}
	if want := (model.Transposition{OctaveChange: -1}); s.Parts[1].Transpose != want {
		t.Errorf("the lower staff transposes by %+v, want %+v",
			s.Parts[1].Transpose, want)
	}
}

// The treble clef with an 8 under it is an octave of its own, on top of
// whatever the instrument does: the file's notes are drawn an octave above
// where it has them, and the staff sounds an octave further down for it.
func TestTheOctaveClefAddsToTheTransposition(t *testing.T) {
	bar := `
  <measure number="1">
    <attributes>
      <divisions>1</divisions>
      <clef><sign>G</sign><line>2</line><clef-octave-change>-1</clef-octave-change></clef>
      <transpose><diatonic>-1</diatonic><chromatic>-2</chromatic></transpose>
    </attributes>
    <note><pitch><step>D</step><octave>3</octave></pitch>
      <duration>4</duration><type>whole</type></note>
  </measure>`
	p := score(t, bar).Parts[0]
	if want := (model.Transposition{Diatonic: -1, Chromatic: -2, OctaveChange: -1}); p.Transpose != want {
		t.Errorf("the staff transposes by %+v, want %+v", p.Transpose, want)
	}
	n := firstNote(t, p)
	// The file's D below middle C, a tone down: the C below it.
	if got := p.Transpose.Apply(n.Pitch).MIDI(); got != 48 {
		t.Errorf("the note sounds as key %d, want 48: what is heard must not "+
			"depend on which clef it is drawn in", got)
	}
}

// The specification makes the semitones a decimal. A whole number written
// as one, or a quarter tone, must not end the import.
func TestADecimalTranspositionIsRead(t *testing.T) {
	p := score(t, transposedBar(
		`<transpose><diatonic>-1</diatonic><chromatic>-2.0</chromatic></transpose>`)).Parts[0]
	if want := (model.Transposition{Diatonic: -1, Chromatic: -2}); p.Transpose != want {
		t.Errorf("the staff transposes by %+v, want %+v", p.Transpose, want)
	}
}
