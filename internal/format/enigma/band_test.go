/*
 * band_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package enigma

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

/*
 * What a band arrangement of a song holds that the files read before it did
 * not: a flat key, a chorus repeated with a first and a second ending, a
 * metronome mark typed in a music font, short curves from one note to the
 * next, a fermata and a trill. Each of them was lost or misread in Last
 * Christmas, a .musx made for a wind band, and every part Finale printed
 * from it is the measure of what came out.
 */

// Four bars in F: a double bar after the first, the second opening a
// repeat that the third closes, the third the first ending and the fourth
// the second. In the first bar an F slurred, as Finale writes it, by a tie
// onto the G after it, and the G held under a fermata with a trill. A tempo
// with its metronome mark typed in EngraverTextT over the first bar.
const enigmaBand = `<?xml version="1.0" encoding="UTF-8"?>
<finale version="27.4" xmlns="http://www.makemusic.com/2012/finale">
  <others>
    <instUsed cmper="0" inci="0"><inst>1</inst></instUsed>
    <staffSpec cmper="1"><staffLines>5</staffLines></staffSpec>
    <textBlock cmper="21"><textID>66</textID><textTag>expression</textTag></textBlock>
    <articDef cmper="10"><charMain>85</charMain><charAlt>117</charAlt></articDef>
    <articDef cmper="11"><charMain>217</charMain><charAlt>217</charAlt></articDef>
    <measSpec cmper="1"><keySig><key>255</key></keySig><beats>4</beats><divbeat>1024</divbeat><barline>double</barline></measSpec>
    <measSpec cmper="2"><keySig><key>255</key></keySig><beats>4</beats><divbeat>1024</divbeat><barline>normal</barline><forRepBar/></measSpec>
    <measSpec cmper="3"><keySig><key>255</key></keySig><beats>4</beats><divbeat>1024</divbeat><barline>normal</barline><bacRepBar/><barEnding/></measSpec>
    <measSpec cmper="4"><keySig><key>255</key></keySig><beats>4</beats><divbeat>1024</divbeat><barline>normal</barline><barEnding/></measSpec>
    <frameSpec cmper="1" inci="0"><startEntry>1</startEntry><endEntry>2</endEntry></frameSpec>
    <markingsCategory cmper="2"><categoryType>tempoMarks</categoryType></markingsCategory>
    <textExprDef cmper="20">
      <textIDKey>21</textIDKey><categoryID>2</categoryID>
      <value>108</value><auxdata1>1024</auxdata1><playType>time</playType>
    </textExprDef>
    <measExprAssign cmper="1" inci="0">
      <textExprID>20</textExprID><staffAssign>-1</staffAssign><staffList>1</staffList>
    </measExprAssign>
    <repeatBack cmper="3"><target>2</target></repeatBack>
    <repeatEndingStart cmper="3"><trigger>onPass</trigger></repeatEndingStart>
    <repeatEndingStart cmper="4"><trigger>onPass</trigger></repeatEndingStart>
    <repeatPassList cmper="3"><act>1</act></repeatPassList>
    <repeatPassList cmper="4"><act>2</act></repeatPassList>
  </others>
  <details>
    <articAssign entnum="2" inci="0"><articDef>10</articDef></articAssign>
    <articAssign entnum="2" inci="1"><articDef>11</articDef></articAssign>
    <gfhold cmper1="1" cmper2="1"><clefID>0</clefID><frame1>1</frame1></gfhold>
  </details>
  <entries>
    <entry entnum="1" prev="0" next="2">
      <dura>2048</dura><numNotes>1</numNotes><isValid/><isNote/>
      <note id="1"><harmLev>0</harmLev><harmAlt>0</harmAlt><tieStart/></note>
    </entry>
    <entry entnum="2" prev="1" next="0">
      <dura>2048</dura><numNotes>1</numNotes><isValid/><isNote/>
      <note id="1"><harmLev>1</harmLev><harmAlt>0</harmAlt></note>
    </entry>
  </entries>
  <texts>
    <expression number="66">^fontTxt(Times New Roman,8192)^size(14)^nfx(1)Moderato  ^fontMus(EngraverTextT,8194)^size(12)^nfx(0){q = c 108} </expression>
  </texts>
</finale>`

func TestTheBandArrangementIsReadWhole(t *testing.T) {
	score, err := Import(bytes.NewReader(fixture(t, enigmaBand)))
	if score == nil {
		t.Fatalf("nothing was read: %v", err)
	}
	// Nothing in it is passed over.
	if err != nil {
		t.Errorf("something was reported as not read: %v %v", err, err.(*PartialError).Skipped)
	}
}

// One flat is the word 0x00FF: read whole it is 255 sharps, which is no key,
// and the music came out in C — every note a fourth low, since Finale writes
// a note as a step of the key.
func TestAFlatKeyIsRead(t *testing.T) {
	score := read1(t, fixture(t, enigmaBand))
	p := score.Parts[0]
	if p.Key.Fifths != -1 || p.Key.Mode != model.Major {
		t.Errorf("the key is %+v, want one flat, major", p.Key)
	}
	first := p.Measures[0].Voices[0].Elements[0].(*model.Note)
	if got := spell(first.Pitch); got != "F4" {
		t.Errorf("the tonic is %s, want F4", got)
	}
}

func TestTheKeyWordIsTakenApart(t *testing.T) {
	for _, c := range []struct{ word, fifths, mode int }{
		{0, 0, 0}, {2, 2, 0}, {255, -1, 0}, {254, -2, 0}, {0x01FE, -2, 1},
	} {
		w := c.word
		doc := document{}
		doc.Others.Bars = []measSpec{{Cmper: 1, Key: &w}}
		splitKeys(&doc)
		b := doc.Others.Bars[0]
		if *b.Key != c.fifths || b.Mode != c.mode {
			t.Errorf("%#x came out %d in mode %d, want %d in mode %d",
				c.word, *b.Key, b.Mode, c.fifths, c.mode)
		}
	}
}

// The repeat signs are drawn where Finale draws them — the forward one in
// place of the double bar before it — and the endings over their bars: the
// first closed where the music goes back, the last left open.
func TestRepeatsAndTheirEndings(t *testing.T) {
	score := read1(t, fixture(t, enigmaBand))
	ms := score.Parts[0].Measures
	want := []model.BarlineStyle{model.BarRepeatStart, model.BarSingle, model.BarRepeatEnd, model.BarFinal}
	for i, w := range want {
		if got := ms[i].RightBarline; got != w {
			t.Errorf("bar %d closes with %v, want %v", i+1, got, w)
		}
	}
	if ms[0].Ending != nil || ms[1].Ending != nil {
		t.Error("an ending over a bar before the endings")
	}
	if e := ms[2].Ending; e == nil || e.Label() != "1." || !e.Start || !e.Stop || e.Open {
		t.Errorf("the first ending is %+v, want 1., one bar, closed", e)
	}
	if e := ms[3].Ending; e == nil || e.Label() != "2." || !e.Start || !e.Stop || !e.Open {
		t.Errorf("the second ending is %+v, want 2., one bar, open", e)
	}
	// And it plays as written: round once, the first ending, then the
	// second.
	var bars []int
	for _, at := range score.PlayOrder() {
		bars = append(bars, at+1)
	}
	if got, want := bars, []int{1, 2, 3, 2, 4}; !equalInts(got, want) {
		t.Errorf("it plays bars %v, want %v", got, want)
	}
}

// A tie onto the next note at another pitch is drawn by Finale as a short
// curve from one to the other, which is a slur.
func TestATieOntoAnotherPitchIsASlur(t *testing.T) {
	score := read1(t, fixture(t, enigmaBand))
	els := score.Parts[0].Measures[0].Voices[0].Elements
	f, g := els[0].(*model.Note), els[1].(*model.Note)
	if f.TieStart || g.TieStop {
		t.Error("a tie was kept between an F and a G")
	}
	if f.SlurStart != 1 || g.SlurStop != 1 {
		t.Errorf("the slur is %d..%d, want the F to the G", f.SlurStart, g.SlurStop)
	}
}

// 'U' in Finale's music font is the fermata, not a down-bow; 217 is "tr".
func TestTheFermataAndTheTrill(t *testing.T) {
	score := read1(t, fixture(t, enigmaBand))
	g := score.Parts[0].Measures[0].Voices[0].Elements[1].(*model.Note)
	if !g.HasArticulation(model.Fermata) || g.HasArticulation(model.DownBow) {
		t.Errorf("the G has %v, want a fermata", g.Articulations)
	}
	if g.Trill == nil || !g.Trill.Start || !g.Trill.Stop {
		t.Errorf("the G's trill is %+v, want one on that note", g.Trill)
	}
}

// "Moderato (♩ = c. 108)", typed as "Moderato" and "{q = c 108}" in a
// music-text font, is the words and a metronome mark, printed once and at
// the head of the score.
func TestATypedMetronomeMarkIsTheMark(t *testing.T) {
	score := read1(t, fixture(t, enigmaBand))
	tm := score.Tempo
	if tm.Text != "Moderato" || tm.BPM != 108 || tm.Unit != (model.Duration{Num: 1, Den: 4}) ||
		!tm.Parens || !tm.Circa || tm.Hidden || tm.Silent {
		t.Errorf("the tempo is %+v, want Moderato (♩ = c. 108)", tm)
	}
	if score.Parts[0].Measures[0].Tempo != nil {
		t.Error("the opening tempo is on the first bar as well, and is printed twice")
	}
}

func TestMusicFontTextIsReadAsItPrints(t *testing.T) {
	for in, want := range map[string]string{
		"^fontMus(EngraverTextT,8194)^size(12){q = c 108}":                     "(♩ = c. 108)",
		"^fontTxt(Maestro,0)h.^fontTxt(Times New Roman,0) = 60":                "𝅗𝅥. = 60",
		"^fontTxt(Times New Roman,8192)^size(14)^nfx(1)Moderato quasi":         "Moderato quasi",
		"^font(JazzText,8191)Trumpet in B♭ 1":                                  "Trumpet in B♭ 1",
		"^fontTxt(MaestroTimes,0)Allegro ^fontMus(EngraverTextT,0)e^nfx(0)=72": "Allegro ♪=72",
	} {
		if got := enigmaText(in); got != want {
			t.Errorf("%q came out %q, want %q", in, got, want)
		}
	}
}

// A score with no tempo written over its first bar prints none: Finale
// draws no tempo nobody wrote, and the speed is the one a score has.
func TestNoTempoIsPrintedWhereNoneIsWritten(t *testing.T) {
	score := read1(t, fixture(t, enigmaSample))
	if !score.Tempo.Hidden || score.Tempo.BPM != 120 {
		t.Errorf("the tempo is %+v, want 120 and not printed", score.Tempo)
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// A tambourine on a staff of one line, ruled by hand, with its notes
// keeping a place -4 that no layout gives a tambourine: Finale prints them
// on the line, where the layouts put it, and so is it read.
const enigmaTambourine = `<?xml version="1.0" encoding="UTF-8"?>
<finale version="27.4" xmlns="http://www.makemusic.com/2012/finale">
  <others>
    <instUsed cmper="0" inci="0"><inst>1</inst></instUsed>
    <staffSpec cmper="1">
      <customStaff><staffLine>13</staffLine></customStaff>
      <notationStyle>percussion</notationStyle><defaultClef>12</defaultClef>
    </staffSpec>
    <measSpec cmper="1"><beats>4</beats><divbeat>1024</divbeat></measSpec>
    <frameSpec cmper="1" inci="0"><startEntry>1</startEntry><endEntry>2</endEntry></frameSpec>
    <percussionNoteInfo cmper="1" inci="0"><percNoteType>7</percNoteType><harmLev>7</harmLev><closedNotehead>57508</closedNotehead></percussionNoteInfo>
    <percussionNoteInfo cmper="2" inci="0"><percNoteType>7</percNoteType><harmLev>6</harmLev><closedNotehead>57508</closedNotehead></percussionNoteInfo>
    <percussionNoteInfo cmper="3" inci="0"><percNoteType>7</percNoteType><harmLev>7</harmLev><closedNotehead>57508</closedNotehead></percussionNoteInfo>
    <percussionNoteInfo cmper="3" inci="1"><percNoteType>9</percNoteType><harmLev>11</harmLev><closedNotehead>57513</closedNotehead></percussionNoteInfo>
  </others>
  <details>
    <gfhold cmper1="1" cmper2="1"><clefID>12</clefID><frame1>1</frame1></gfhold>
    <percussionNoteCode entnum="1" inci="0"><noteID>1</noteID><noteCode>7</noteCode></percussionNoteCode>
    <percussionNoteCode entnum="2" inci="0"><noteID>1</noteID><noteCode>9</noteCode></percussionNoteCode>
  </details>
  <entries>
    <entry entnum="1" prev="0" next="2">
      <dura>2048</dura><numNotes>1</numNotes><isValid/><isNote/>
      <note id="1"><harmLev>-4</harmLev><harmAlt>1</harmAlt></note>
    </entry>
    <entry entnum="2" prev="1" next="0">
      <dura>2048</dura><numNotes>1</numNotes><isValid/><isNote/>
      <note id="1"><harmLev>11</harmLev><harmAlt>0</harmAlt></note>
    </entry>
  </entries>
</finale>`

func TestAOneLineDrumStaff(t *testing.T) {
	score, err := Import(bytes.NewReader(fixture(t, enigmaTambourine)))
	if score == nil {
		t.Fatalf("nothing was read: %v", err)
	}
	if err != nil {
		t.Errorf("something was reported as not read: %v", err.(*PartialError).Skipped)
	}
	p := score.Parts[0]
	if p.StaffLines != 1 {
		t.Errorf("the staff is ruled with %d lines, want one", p.StaffLines)
	}
	els := p.Measures[0].Voices[0].Elements
	// On the line, where two of the three layouts put the tambourine.
	if got := els[0].(*model.Note).Pitch; got != (model.Pitch{Step: model.StepC, Octave: 4}) {
		t.Errorf("the tambourine is written at %s, want on the middle line", spell(got))
	}
	// A note whose own place is one its layout gives it stays there.
	if got := els[1].(*model.Note); got.Pitch != (model.Pitch{Step: model.StepG, Octave: 4}) ||
		got.Head != model.HeadX {
		t.Errorf("the cymbal is %s with a %v head, want the top line and a cross", spell(got.Pitch), got.Head)
	}
}

func TestStavesRuledOtherwiseAreDrawnWithFiveAndSaid(t *testing.T) {
	r := &reader{skipped: map[string]int{}}
	if n := customLines([]int{11, 12, 13, 14, 15}, r); n != 0 || len(r.skipped) != 0 {
		t.Errorf("an ordinary staff ruled by hand came out %d lines, reported %v", n, r.skipped)
	}
	if n := customLines([]int{12, 14}, r); n != 0 || len(r.skipped) != 1 {
		t.Errorf("two lines came out %d, reported %v", n, r.skipped)
	}
}

// A chord on a drum staff is several instruments, each with its own code:
// a kick under a cymbal is not a cymbal twice. Read with one code for the
// entry, the kick was checked against the cymbal's place and moved there.
func TestEachNoteOfADrumChordIsItsOwnInstrument(t *testing.T) {
	doc := strings.Replace(enigmaTambourine,
		`<note id="1"><harmLev>11</harmLev><harmAlt>0</harmAlt></note>`,
		`<note id="1"><harmLev>7</harmLev><harmAlt>0</harmAlt></note>
      <note id="2"><harmLev>11</harmLev><harmAlt>0</harmAlt></note>`, 1)
	doc = strings.Replace(doc,
		`<percussionNoteCode entnum="2" inci="0"><noteID>1</noteID><noteCode>9</noteCode></percussionNoteCode>`,
		`<percussionNoteCode entnum="2" inci="0"><noteID>1</noteID><noteCode>7</noteCode></percussionNoteCode>
    <percussionNoteCode entnum="2" inci="1"><noteID>2</noteID><noteCode>9</noteCode></percussionNoteCode>`, 1)
	score := read1(t, fixture(t, doc))
	chord, ok := score.Parts[0].Measures[0].Voices[0].Elements[1].(*model.Chord)
	if !ok {
		t.Fatal("the two instruments are not one chord")
	}
	got := []string{spell(chord.Notes[0].Pitch), spell(chord.Notes[1].Pitch)}
	if got[0] != "C4" || got[1] != "G4" || chord.Notes[0].Head != model.HeadNormal || chord.Notes[1].Head != model.HeadX {
		t.Errorf("the chord is %v with heads %v %v, want the tambourine on the line and the cymbal's cross on top",
			got, chord.Notes[0].Head, chord.Notes[1].Head)
	}
}
