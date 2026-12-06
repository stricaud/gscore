/*
 * gpif_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Guitar Pro 7's .gp: a zip with the score as XML, read into the same song
 * the binary versions are read into.
 */

package guitarpro

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/format"
	"github.com/stricaud/gscore/internal/model"
)

// gp7File packs a score.gpif into the archive Guitar Pro writes.
func gp7File(t *testing.T, gpif string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"VERSION":            "7.0",
		"Content/score.gpif": gpif,
	} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// aSong is two bars for a guitar and a drum kit. The guitar's first bar
// is a grace note into a dead strum, a slide and a bend; its second is a
// note tied over from the first and sung to. The kit plays a snare and a
// hi-hat. The bars repeat, the second is the first ending, and the speed
// is 100 to the quarter.
const aSong = `<?xml version="1.0" encoding="utf-8"?>
<GPIF>
 <Score><Title><![CDATA[A Song]]></Title><Artist><![CDATA[A Band]]></Artist>
  <Music><![CDATA[Somebody]]></Music></Score>
 <MasterTrack><Tracks>0 1</Tracks><Automations>
  <Automation><Type>Tempo</Type><Linear>false</Linear><Bar>0</Bar><Position>0</Position><Value>100 2</Value></Automation>
 </Automations></MasterTrack>
 <Tracks>
  <Track id="0"><Name><![CDATA[Guitar]]></Name>
   <InstrumentSet><Type>electricGuitar</Type><LineCount>5</LineCount><Elements/></InstrumentSet>
   <Lyrics dispatched="true"><Line><Text><![CDATA[Hel- lo]]></Text><Offset>0</Offset></Line></Lyrics>
   <Staves><Staff><Properties>
    <Property name="CapoFret"><Fret>0</Fret></Property>
    <Property name="FretCount"><Number>22</Number></Property>
    <Property name="Tuning"><Pitches>40 45 50 55 59 64</Pitches></Property>
   </Properties></Staff></Staves>
   <Sounds><Sound><MIDI><Program>29</Program></MIDI></Sound></Sounds>
  </Track>
  <Track id="1"><Name><![CDATA[Drums]]></Name>
   <InstrumentSet><Type>drumKit</Type><LineCount>5</LineCount><Elements>
    <Element><Name>Snare</Name><Articulations>
     <Articulation><Name>Snare (hit)</Name><OutputMidiNumber>38</OutputMidiNumber></Articulation>
    </Articulations></Element>
    <Element><Name>Charley</Name><Articulations>
     <Articulation><Name>Hi-Hat (closed)</Name><OutputMidiNumber>42</OutputMidiNumber></Articulation>
    </Articulations></Element>
   </Elements></InstrumentSet>
   <Staves><Staff><Properties><Property name="Tuning"><Pitches>0 0 0 0 0 0</Pitches></Property></Properties></Staff></Staves>
  </Track>
 </Tracks>
 <MasterBars>
  <MasterBar><Key><AccidentalCount>1</AccidentalCount><Mode>Major</Mode></Key><Time>4/4</Time>
   <Repeat start="true" end="false" count="0"/><Section><Letter><![CDATA[A]]></Letter><Text><![CDATA[Intro]]></Text></Section>
   <Bars>0 2</Bars><TripletFeel>Triplet8th</TripletFeel></MasterBar>
  <MasterBar><Key><AccidentalCount>1</AccidentalCount><Mode>Major</Mode></Key><Time>4/4</Time>
   <Repeat start="false" end="true" count="2"/><AlternateEndings>1</AlternateEndings>
   <Fermatas><Fermata><Type>Medium</Type><Offset>0/1</Offset><Length>0.5</Length></Fermata></Fermatas>
   <Bars>1 3</Bars></MasterBar>
 </MasterBars>
 <Bars>
  <Bar id="0"><Clef>G2</Clef><Voices>0 -1 -1 -1</Voices></Bar>
  <Bar id="1"><Clef>G2</Clef><Voices>1 -1 -1 -1</Voices></Bar>
  <Bar id="2"><Clef>Neutral</Clef><Voices>2 -1 -1 -1</Voices></Bar>
  <Bar id="3"><Clef>Neutral</Clef><Voices>3 -1 -1 -1</Voices></Bar>
 </Bars>
 <Voices>
  <Voice id="0"><Beats>0 1 2 3 4</Beats></Voice>
  <Voice id="1"><Beats>5 6</Beats></Voice>
  <Voice id="2"><Beats>7 7 7 7</Beats></Voice>
  <Voice id="3"><Beats>8</Beats></Voice>
 </Voices>
 <Beats>
  <Beat id="0"><GraceNotes>BeforeBeat</GraceNotes><Dynamic>F</Dynamic><Rhythm ref="2"/><Notes>0</Notes></Beat>
  <Beat id="1"><Dynamic>MF</Dynamic><Rhythm ref="0"/><Notes>1 2</Notes><Lyrics><Line><![CDATA[Hel-]]></Line></Lyrics></Beat>
  <Beat id="2"><Dynamic>MF</Dynamic><Rhythm ref="0"/><Notes>3</Notes><Lyrics><Line><![CDATA[lo]]></Line></Lyrics></Beat>
  <Beat id="3"><Dynamic>MF</Dynamic><Rhythm ref="0"/><Notes>4</Notes></Beat>
  <Beat id="4"><Dynamic>MF</Dynamic><Rhythm ref="0"/><Notes>5</Notes></Beat>
  <Beat id="5"><Dynamic>MF</Dynamic><Rhythm ref="1"/><Notes>6</Notes></Beat>
  <Beat id="6"><Dynamic>MF</Dynamic><Rhythm ref="1"/></Beat>
  <Beat id="7"><Dynamic>F</Dynamic><Rhythm ref="0"/><Notes>7 8</Notes></Beat>
  <Beat id="8"><Dynamic>F</Dynamic><Rhythm ref="3"/><Notes>7</Notes></Beat>
 </Beats>
 <Notes>
  <Note id="0"><Properties><Property name="String"><String>3</String></Property><Property name="Fret"><Fret>5</Fret></Property></Properties></Note>
  <Note id="1"><Properties><Property name="String"><String>3</String></Property><Property name="Fret"><Fret>7</Fret></Property></Properties></Note>
  <Note id="2"><Properties><Property name="String"><String>4</String></Property><Property name="Fret"><Fret>1</Fret></Property><Property name="Muted"><Enable/></Property></Properties></Note>
  <Note id="3"><Properties><Property name="String"><String>2</String></Property><Property name="Fret"><Fret>5</Fret></Property><Property name="Slide"><Flags>1</Flags></Property></Properties></Note>
  <Note id="4"><Properties><Property name="String"><String>2</String></Property><Property name="Fret"><Fret>7</Fret></Property>
   <Property name="Bended"><Enable/></Property><Property name="BendOriginValue"><Float>0</Float></Property>
   <Property name="BendMiddleValue"><Float>50</Float></Property><Property name="BendDestinationValue"><Float>100</Float></Property></Properties></Note>
  <Note id="5"><Tie origin="true" destination="false"/><Properties><Property name="String"><String>0</String></Property><Property name="Fret"><Fret>3</Fret></Property></Properties></Note>
  <Note id="6"><Tie origin="false" destination="true"/><Properties><Property name="String"><String>0</String></Property><Property name="Fret"><Fret>3</Fret></Property></Properties></Note>
  <Note id="7"><InstrumentArticulation>0</InstrumentArticulation><Properties><Property name="Midi"><Number>38</Number></Property></Properties></Note>
  <Note id="8"><InstrumentArticulation>1</InstrumentArticulation><Properties><Property name="Midi"><Number>42</Number></Property></Properties></Note>
 </Notes>
 <Rhythms>
  <Rhythm id="0"><NoteValue>Quarter</NoteValue></Rhythm>
  <Rhythm id="1"><NoteValue>Half</NoteValue></Rhythm>
  <Rhythm id="2"><NoteValue>16th</NoteValue></Rhythm>
  <Rhythm id="3"><NoteValue>Whole</NoteValue></Rhythm>
 </Rhythms>
</GPIF>`

func readGP7(t *testing.T) *model.Score {
	t.Helper()
	s, err := ImportGP7(bytes.NewReader(gp7File(t, aSong)))
	if err != nil {
		t.Fatalf("read with %v", err)
	}
	return s
}

func TestAGuitarPro7FileIsOpened(t *testing.T) {
	imp, err := format.ImporterFor("song.gp")
	if err != nil {
		t.Fatalf("a .gp is refused: %v", err)
	}
	if imp.Name() != "Guitar Pro 7" {
		t.Errorf("a .gp goes to %s", imp.Name())
	}
	if _, err := format.ImporterFor("song.gpx"); err == nil {
		t.Error("Guitar Pro 6's .gpx, which is another container, is taken as readable")
	}
}

func TestTheSongAndItsBarsAreRead(t *testing.T) {
	s := readGP7(t)
	if s.Identity.Title != "A Song" || s.Identity.Subtitle != "A Band" || s.Identity.Composer != "Somebody" {
		t.Errorf("the credits are %+v", s.Identity)
	}
	if s.Tempo.BPM != 100 {
		t.Errorf("the speed is %d", s.Tempo.BPM)
	}
	if len(s.Parts) != 2 {
		t.Fatalf("%d staves, want the guitar and the kit", len(s.Parts))
	}
	g := s.Parts[0]
	if g.Key.Fifths != 1 || g.Instrument != 29 || g.Tab == nil || g.Tab.Frets != 22 {
		t.Errorf("the guitar: key %d, program %d, tab %+v", g.Key.Fifths, g.Instrument, g.Tab)
	}
	if g.Tab != nil && g.Tab.Strings[0].MIDI() != 64 {
		t.Errorf("the tab's top string is %v, want the high E", g.Tab.Strings[0])
	}
	m0, m1 := g.Measures[0], g.Measures[1]
	if m0.Marker != "Intro" {
		t.Errorf("the first bar's marker is %q", m0.Marker)
	}
	if m1.RightBarline != model.BarRepeatEnd {
		t.Errorf("the second bar ends with %v", m1.RightBarline)
	}
	if e := m1.Ending; e == nil || len(e.Numbers) != 1 || e.Numbers[0] != 1 {
		t.Errorf("the ending is %+v", e)
	}
	for i, m := range g.Measures {
		if d := m.Voices[0].Duration(); d.Cmp(model.Duration{Num: 1, Den: 1}) != 0 {
			t.Errorf("bar %d holds %v: the grace note took time", i+1, d)
		}
	}
}

func TestWhatIsPlayedOnTheStringsIsRead(t *testing.T) {
	s := readGP7(t)
	els := s.Parts[0].Measures[0].Voices[0].Elements
	// The strum: the G string at the seventh fret, which the grace note
	// leads to, and the B string damped.
	strum, ok := els[0].(*model.Chord)
	if !ok {
		t.Fatalf("the first beat is %T", els[0])
	}
	var fretted, damped *model.Note
	for _, n := range strum.Notes {
		if n.Head == model.HeadX {
			damped = n
		} else {
			fretted = n
		}
	}
	if fretted == nil || fretted.Pitch.MIDI() != 62 || fretted.String != 3 || fretted.Fret != 7 {
		t.Errorf("the fretted note is %+v", fretted)
	}
	if damped == nil || damped.String != 2 {
		t.Errorf("the damped string is %+v", damped)
	}
	if fretted != nil && (fretted.Grace == nil || fretted.Grace.Notes[0].Fret != 5) {
		t.Errorf("the grace note is %+v", fretted.Grace)
	}
	if len(strum.Lyrics) != 1 || strum.Lyrics[0].Text != "Hel" ||
		strum.Lyrics[0].Syllabic != model.SyllableBegin {
		t.Errorf("the first syllable is %+v", strum.Lyrics)
	}
	slid := els[1].(*model.Note)
	if !hasTech(slid.Techniques, model.SlideUp) || len(slid.Lyrics) != 1 ||
		slid.Lyrics[0].Syllabic != model.SyllableEnd {
		t.Errorf("the slide is %v sung %+v", slid.Techniques, slid.Lyrics)
	}
	if bent := els[2].(*model.Note); !hasTech(bent.Techniques, model.BendFull) {
		t.Errorf("the bend is %v", bent.Techniques)
	}
	held := els[3].(*model.Note)
	over := s.Parts[0].Measures[1].Voices[0].Elements[0].(*model.Note)
	if !held.TieStart || !over.TieStop || over.Pitch != held.Pitch {
		t.Errorf("the tie over the barline: %v~ %v", held.TieStart, over.TieStop)
	}
	if len(over.Articulations) == 0 || over.Articulations[0] != model.Fermata {
		t.Errorf("the fermata is not on the second bar's first beat: %v", over.Articulations)
	}
}

func TestTheKitIsPlayedByItsKeys(t *testing.T) {
	s := readGP7(t)
	d := s.Parts[1]
	if d.Clef != model.Percussion {
		t.Fatalf("the kit is on a %v staff", d.Clef)
	}
	hit, ok := d.Measures[0].Voices[0].Elements[0].(*model.Chord)
	if !ok {
		t.Fatalf("the first hit is %T", d.Measures[0].Voices[0].Elements[0])
	}
	keys := map[int]bool{}
	for _, n := range hit.Notes {
		keys[n.Percussion] = true
	}
	if !keys[38] || !keys[42] {
		t.Errorf("the kit struck %v, want the snare and the closed hi-hat", keys)
	}
}

func TestTheFeelIsSaid(t *testing.T) {
	s := readGP7(t)
	first := s.Parts[0].Measures[0].Voices[0].Elements[0].(*model.Chord)
	said := false
	for _, tx := range first.Texts {
		if strings.Contains(tx.Text, "triplet feel") {
			said = true
		}
	}
	if !said {
		t.Errorf("the triplet feel is not written: %+v", first.Texts)
	}
}

func hasTech(ts []model.Technique, want model.Technique) bool {
	for _, t := range ts {
		if t == want {
			return true
		}
	}
	return false
}

func TestAPianoInGuitarPro7IsOnAStaff(t *testing.T) {
	piano := strings.Replace(aSong, "<Type>electricGuitar</Type>", "<Type>acousticPiano</Type>", 1)
	s, err := ImportGP7(bytes.NewReader(gp7File(t, piano)))
	if err != nil {
		t.Fatalf("read with %v", err)
	}
	// On a staff, and not in the guitar's octave treble: the clef is the
	// one its notes sit in, which for this guitar's music is the bass.
	if p := s.Parts[0]; p.Tab != nil || p.Clef != model.Bass {
		t.Errorf("the piano is tab %v in the %v clef", p.Tab != nil, p.Clef)
	}
}

func TestATransposedStaffIsWrittenWhereGuitarProDrawsIt(t *testing.T) {
	// Songsterr's exports transpose every track an octave down, the piano
	// as much as the guitar: the notes are drawn an octave above where
	// they sound.
	piano := strings.Replace(aSong, "<Type>electricGuitar</Type>", "<Type>acousticPiano</Type>", 1)
	piano = strings.Replace(piano, "<Name><![CDATA[Guitar]]></Name>",
		"<Name><![CDATA[Guitar]]></Name><Transpose><Chromatic>0</Chromatic><Octave>-1</Octave></Transpose>", 1)
	s, err := ImportGP7(bytes.NewReader(gp7File(t, piano)))
	if err != nil {
		t.Fatalf("read with %v", err)
	}
	p := s.Parts[0]
	if p.Transpose.OctaveChange != -1 {
		t.Errorf("the staff is transposed %+v, want an octave down", p.Transpose)
	}
	// The strum's fretted note sounds D4, so it is written D5 and still
	// heard as D4.
	strum := p.Measures[0].Voices[0].Elements[0].(*model.Chord)
	var d *model.Note
	for _, n := range strum.Notes {
		if n.Head != model.HeadX {
			d = n
		}
	}
	if d == nil || d.Pitch.MIDI() != 74 || p.Transpose.Apply(d.Pitch).MIDI() != 62 {
		t.Errorf("the note is written %v and sounds %v, want D5 sounding D4",
			d.Pitch, p.Transpose.Apply(d.Pitch))
	}
}
