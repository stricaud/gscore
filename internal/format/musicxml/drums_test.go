/*
 * drums_test.go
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
 * Drums.
 *
 * A drum has no pitch, so MusicXML writes two other things about it: where
 * on the staff its notehead is drawn, and which of the part's instruments
 * it is. The instrument is the one that says what is struck — the part
 * lists a bass drum, a snare and a hi-hat, each with its General MIDI key,
 * and every note names one of them.
 *
 * Only the position was read. A drum kit staff added to "Black and Tan
 * Fantasy" came back as notes at F, C and A, and was played as those notes
 * on a piano: the ride pattern as a repeated high F over the whole piece.
 */

// kit is a drum part declaring a bass drum, a snare and a closed hi-hat
// the way MuseScore, Finale and Dorico all do.
const kit = `
  <score-part id="P1">
    <part-name>Drum Kit</part-name>
    <score-instrument id="P1-I37"><instrument-name>Bass Drum</instrument-name></score-instrument>
    <score-instrument id="P1-I39"><instrument-name>Snare</instrument-name></score-instrument>
    <score-instrument id="P1-I43"><instrument-name>Hi-Hat</instrument-name></score-instrument>
    <midi-instrument id="P1-I37"><midi-channel>10</midi-channel><midi-program>1</midi-program>
      <midi-unpitched>37</midi-unpitched></midi-instrument>
    <midi-instrument id="P1-I39"><midi-channel>10</midi-channel><midi-program>1</midi-program>
      <midi-unpitched>39</midi-unpitched></midi-instrument>
    <midi-instrument id="P1-I43"><midi-channel>10</midi-channel><midi-program>1</midi-program>
      <midi-unpitched>43</midi-unpitched></midi-instrument>
  </score-part>`

const drumClef = `
    <attributes>
      <divisions>1</divisions>
      <clef><sign>percussion</sign><line>2</line></clef>
    </attributes>`

// stroke is one quarter note of a drum part.
func stroke(step string, octave int, more string) string {
	return `
    <note><unpitched><display-step>` + step + `</display-step><display-octave>` +
		string(rune('0'+octave)) + `</display-octave></unpitched>
      <duration>1</duration>` + more + `</note>`
}

// drumsIn is every note of a staff's first bar, chords opened out.
func drumsIn(t *testing.T, p *model.Part) []*model.Note {
	t.Helper()
	var out []*model.Note
	for _, el := range p.Measures[0].Voices[0].Elements {
		switch e := el.(type) {
		case *model.Note:
			out = append(out, e)
		case *model.Chord:
			out = append(out, e.Notes...)
		}
	}
	return out
}

func TestADrumIsTheInstrumentItsNoteNames(t *testing.T) {
	// The hi-hat on the space above the staff, where most programs write
	// it and gscore's own kit writes the crash. What sounds is what the
	// note says it is, not what gscore would have drawn there.
	bar := `<part id="P1"><measure number="1">` + drumClef +
		stroke("F", 4, `<instrument id="P1-I37"/><voice>1</voice><type>quarter</type>`) +
		stroke("C", 5, `<instrument id="P1-I39"/><voice>1</voice><type>quarter</type>`) +
		stroke("G", 5, `<instrument id="P1-I43"/><voice>1</voice><type>quarter</type>
		  <notehead>x</notehead>`) +
		stroke("G", 5, `<instrument id="P1-I43"/><voice>1</voice><type>quarter</type>`) +
		`</measure></part>`
	s, said := read(t, kit, bar)
	if len(said) != 0 {
		t.Errorf("the reader complained about an ordinary drum part: %q", said)
	}
	p := s.Parts[0]
	if p.Clef != model.Percussion {
		t.Fatalf("the staff is in clef %v, want the percussion clef", p.Clef)
	}
	notes := drumsIn(t, p)
	if len(notes) != 4 {
		t.Fatalf("%d strokes read, want 4", len(notes))
	}
	for i, want := range []struct {
		key  int
		head model.NoteheadKind
		name string
	}{
		{36, model.HeadNormal, "bass drum"},
		{38, model.HeadNormal, "snare"},
		{42, model.HeadX, "hi-hat"},
		// No <notehead> on this one: the kit knows a hi-hat is a cross.
		{42, model.HeadX, "hi-hat with no notehead written"},
	} {
		if got := notes[i].Percussion; got != want.key {
			t.Errorf("the %s plays key %d, want %d", want.name, got, want.key)
		}
		if got := notes[i].Head; got != want.head {
			t.Errorf("the %s is drawn with a %v head, want %v", want.name, got, want.head)
		}
	}
	// Where each is drawn, in half spaces up from the bottom line: the
	// space under the second line, the third space, and the space on top
	// of the staff — which is where the file drew the hi-hat, and where
	// it stays, though gscore's own kit would have written it a step up.
	for i, want := range []int{1, 5, 9, 9} {
		if got := notes[i].Pitch.DiatonicIndex() + percussionMiddle; got != want {
			t.Errorf("stroke %d is drawn on staff step %d, want %d", i+1, got, want)
		}
	}
}

// A file that names no instruments has only where each note is drawn, and
// that is read against gscore's own kit. It is the difference between a
// drum part and a tune on a piano.
func TestADrumWithNoInstrumentIsReadByWhereItIsWritten(t *testing.T) {
	bar := `<part id="P1"><measure number="1">` + drumClef +
		stroke("F", 4, `<voice>1</voice><type>quarter</type>`) +
		stroke("C", 5, `<voice>1</voice><type>quarter</type>`) +
		stroke("F", 5, `<voice>1</voice><type>quarter</type><notehead>x</notehead>`) +
		stroke("A", 5, `<voice>1</voice><type>quarter</type><notehead>x</notehead>`) +
		stroke("A", 5, `<voice>1</voice><type>quarter</type><notehead>circle-x</notehead>`) +
		stroke("C", 5, `<voice>1</voice><type>quarter</type><notehead>circle-x</notehead>`) +
		`</measure></part>`
	s, said := read(t,
		`<score-part id="P1"><part-name>Drums</part-name></score-part>`, bar)
	if len(said) != 0 {
		t.Errorf("the reader complained: %q", said)
	}
	notes := drumsIn(t, s.Parts[0])
	for i, want := range []struct {
		key  int
		name string
	}{
		{36, "bass drum"}, {38, "snare"}, {51, "ride"}, {42, "closed hi-hat"},
		// The head tells apart the two that share a place.
		{46, "open hi-hat"}, {37, "side stick"},
	} {
		if i >= len(notes) {
			t.Fatalf("%d strokes read, want 6", len(notes))
		}
		if got := notes[i].Percussion; got != want.key {
			t.Errorf("stroke %d plays key %d, want %d, the %s", i+1, got, want.key, want.name)
		}
	}
}

// A triangle part declares a triangle and writes notes. Saying which
// instrument on every one of them would be saying nothing, so files do not.
func TestAPartOfOneDrumNeedNotNameItOnEveryNote(t *testing.T) {
	triangle := `
  <score-part id="P1">
    <part-name>Triangle</part-name>
    <score-instrument id="P1-I82"><instrument-name>Triangle</instrument-name></score-instrument>
    <midi-instrument id="P1-I82"><midi-channel>10</midi-channel>
      <midi-unpitched>82</midi-unpitched></midi-instrument>
  </score-part>`
	bar := `<part id="P1"><measure number="1">` + drumClef +
		stroke("E", 4, `<voice>1</voice><type>quarter</type>`) + `</measure></part>`
	s, _ := read(t, triangle, bar)
	notes := drumsIn(t, s.Parts[0])
	if len(notes) != 1 || notes[0].Percussion != 81 {
		t.Fatalf("the triangle plays %+v, want one stroke on key 81", notes)
	}
}

// Struck together, each drum of a chord is its own drum.
func TestDrumsStruckTogetherKeepTheirOwnInstruments(t *testing.T) {
	bar := `<part id="P1"><measure number="1">` + drumClef +
		stroke("G", 5, `<instrument id="P1-I43"/><voice>1</voice><type>quarter</type>
		  <notehead>x</notehead>`) + `
    <note><chord/><unpitched><display-step>F</display-step><display-octave>4</display-octave></unpitched>
      <duration>1</duration><instrument id="P1-I37"/><voice>1</voice><type>quarter</type></note>` +
		`</measure></part>`
	s, _ := read(t, kit, bar)
	notes := drumsIn(t, s.Parts[0])
	if len(notes) != 2 {
		t.Fatalf("%d notes read, want a chord of 2", len(notes))
	}
	if notes[0].Percussion != 42 || notes[1].Percussion != 36 {
		t.Errorf("the chord plays keys %d and %d, want the hi-hat's 42 and "+
			"the bass drum's 36", notes[0].Percussion, notes[1].Percussion)
	}
	if notes[0].Head != model.HeadX || notes[1].Head != model.HeadNormal {
		t.Errorf("the chord's heads are %v and %v, want a cross over an "+
			"ordinary one", notes[0].Head, notes[1].Head)
	}
}

// A drum is accented and stemmed like any other note. It used to be handed
// back with nothing read but where it sat.
func TestADrumKeepsItsMarks(t *testing.T) {
	bar := `<part id="P1"><measure number="1">` + drumClef +
		stroke("C", 5, `<instrument id="P1-I39"/><voice>1</voice><type>quarter</type>
		  <stem>up</stem>
		  <notations><articulations><accent/></articulations></notations>`) +
		`</measure></part>`
	s, _ := read(t, kit, bar)
	n := drumsIn(t, s.Parts[0])[0]
	if n.Stem != model.StemUp {
		t.Errorf("the stem is %v, want up", n.Stem)
	}
	accented := false
	for _, a := range n.Marks.Articulations {
		if a == model.Accent {
			accented = true
		}
	}
	if !accented {
		t.Errorf("the accent on the snare was not read: %+v", n.Marks.Articulations)
	}
}

// Some writers give a drum a pitch — the line it is drawn on — and leave it
// to the instrument to say it is a drum. A note that plays the snare's key
// is a snare, however it was spelled.
func TestAPitchedNoteOnADrumInstrumentIsADrum(t *testing.T) {
	bar := `<part id="P1"><measure number="1">` + drumClef + `
    <note><pitch><step>C</step><octave>5</octave></pitch>
      <duration>1</duration><instrument id="P1-I39"/><voice>1</voice><type>quarter</type></note>` +
		`</measure></part>`
	s, _ := read(t, kit, bar)
	n := drumsIn(t, s.Parts[0])[0]
	if n.Percussion != 38 {
		t.Errorf("the note plays key %d, want the snare's 38", n.Percussion)
	}
}

// A staff of notes is not a staff of drums because a notehead is a cross:
// the shape is kept and nothing else changes.
func TestANoteheadOnAnOrdinaryNoteIsOnlyAShape(t *testing.T) {
	s := score(t, `
  <measure number="1">
    <attributes><divisions>1</divisions></attributes>
    <note><pitch><step>C</step><octave>5</octave></pitch>
      <duration>4</duration><type>whole</type><notehead>x</notehead></note>
  </measure>`)
	n := firstNote(t, s.Parts[0])
	if n.Head != model.HeadX {
		t.Errorf("the head is %v, want the cross the file asked for", n.Head)
	}
	if n.Percussion != 0 {
		t.Errorf("an ordinary note was made a drum (key %d)", n.Percussion)
	}
}

// A kit lists many instruments and none of them is the staff's program. A
// part with one pitched instrument among several still gets its program
// from the first that names one.
func TestThePartsProgramIsTheFirstInstrumentsAndNotTheLast(t *testing.T) {
	doubling := `
  <score-part id="P1">
    <part-name>Reed 1</part-name>
    <midi-instrument id="P1-I1"><midi-channel>1</midi-channel><midi-program>72</midi-program></midi-instrument>
    <midi-instrument id="P1-I2"><midi-channel>2</midi-channel><midi-program>66</midi-program></midi-instrument>
  </score-part>`
	s, _ := read(t, doubling, `<part id="P1">`+transposedBar("")+`</part>`)
	if got := s.Parts[0].Instrument; got != model.Clarinet {
		t.Errorf("the staff plays as %v, want the clarinet the part starts on", got)
	}
}

// What the reader says about a drum it had to guess must name the place,
// so that somebody can go and look.
func TestADrumOffTheKitIsReadAsTheNearestAndSaid(t *testing.T) {
	bar := `<part id="P1"><measure number="1">` + drumClef +
		stroke("G", 6, `<voice>1</voice><type>quarter</type>`) + `</measure></part>`
	s, said := read(t,
		`<score-part id="P1"><part-name>Drums</part-name></score-part>`, bar)
	if n := drumsIn(t, s.Parts[0])[0]; n.Percussion == 0 {
		t.Error("the stroke plays nothing; the nearest drum is better than a note on a piano")
	}
	if len(said) != 1 || !strings.Contains(said[0], "G6") {
		t.Errorf("the reader said %q; it should say where the drum was written", said)
	}
}

// <unpitched/> with nothing in it is a drum on the middle line: that is
// where the specification says a note with no place of its own goes.
func TestADrumGivenNoPlaceIsWrittenOnTheMiddleLine(t *testing.T) {
	bar := `<part id="P1"><measure number="1">` + drumClef + `
    <note><unpitched/><duration>1</duration><voice>1</voice><type>quarter</type></note>` +
		`</measure></part>`
	s, _ := read(t,
		`<score-part id="P1"><part-name>Drums</part-name></score-part>`, bar)
	n := drumsIn(t, s.Parts[0])[0]
	if got := n.Pitch.DiatonicIndex() + percussionMiddle; got != 4 {
		t.Errorf("the drum is drawn on staff step %d, want 4, the middle line", got)
	}
	if n.Percussion == 0 {
		t.Error("the drum plays nothing")
	}
}

// A staff of one line is that line and nothing else, and the file counts it
// as its first: a note on it is on the line, and one in the space over it
// is just above — not somewhere under the staff.
func TestADrumOnAOneLineStaffSitsOnItsLine(t *testing.T) {
	bar := `<part id="P1"><measure number="1">
    <attributes>
      <divisions>1</divisions>
      <clef><sign>percussion</sign><line>2</line></clef>
      <staff-details><staff-lines>1</staff-lines></staff-details>
    </attributes>` +
		stroke("E", 4, `<voice>1</voice><type>quarter</type>`) +
		stroke("F", 4, `<voice>1</voice><type>quarter</type>`) +
		`</measure></part>`
	s, _ := read(t,
		`<score-part id="P1"><part-name>Triangle</part-name></score-part>`, bar)
	notes := drumsIn(t, s.Parts[0])
	// gscore draws the one line where the middle of five would be.
	for i, want := range []int{4, 5} {
		if got := notes[i].Pitch.DiatonicIndex() + percussionMiddle; got != want {
			t.Errorf("stroke %d is drawn on staff step %d, want %d", i+1, got, want)
		}
	}
}
