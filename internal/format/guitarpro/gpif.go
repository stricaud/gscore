/*
 * gpif.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package guitarpro

// Guitar Pro 7 and 8 save a .gp: a zip archive holding the score as XML in
// Content/score.gpif, beside the page styles and the view settings, which
// say nothing about the music.
//
// The XML is the music laid out flat and joined up by number. A master bar
// is what every track shares about one bar — its meter, key, repeats,
// endings and section name — and lists, track by track, the number of that
// track's bar. A bar lists up to four voices; a voice lists its beats; a
// beat names its rhythm and lists its notes. Anything that occurs twice is
// written once and pointed at twice, so the same beat can turn up in a
// hundred bars of a riff: nothing here may be changed in place.
//
// It is read into the same song the binary versions are read into, so that
// everything the builder knows — tab, drums, dead notes, slides, bends,
// voltas — is known for these files too, by the same rules. What only this
// version can say has a field of its own on the beat; what gscore has no
// place for is counted and reported with the rest.

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/format"
	"github.com/stricaud/gscore/internal/model"
)

func init() {
	format.RegisterImporter(gp7Importer{})
}

type gp7Importer struct{}

func (gp7Importer) Name() string { return "Guitar Pro 7" }

func (gp7Importer) Extensions() []string { return []string{".gp"} }

func (gp7Importer) Import(r io.Reader) (*model.Score, error) { return ImportGP7(r) }

// ImportGP7 reads a Guitar Pro 7 or 8 file into a score.
func ImportGP7(r io.Reader) (*model.Score, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("guitarpro: %w", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fmt.Errorf("guitarpro: not a Guitar Pro 7 file: %w", err)
	}
	var doc gpif
	found := false
	for _, f := range zr.File {
		if f.Name != "Content/score.gpif" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("guitarpro: %w", err)
		}
		err = xml.NewDecoder(rc).Decode(&doc)
		rc.Close()
		if err != nil {
			return nil, fmt.Errorf("guitarpro: the score in the file cannot be read: %w", err)
		}
		found = true
	}
	if !found {
		return nil, fmt.Errorf("guitarpro: the file holds no score (no Content/score.gpif)")
	}
	b := &builder{missed: map[string]int{}, drums: map[int]int{}}
	b.sg = songOf(&doc, b)
	s := b.build()
	if notes := b.report(); len(notes) > 0 {
		return s, &Partial{Notes: notes}
	}
	return s, nil
}

/* ---------- the XML ---------- */

type gpif struct {
	Score struct {
		Title, SubTitle, Artist, Album string
		Words, Music, WordsAndMusic    string
		Copyright                      string
	}
	Automations []struct {
		Type     string
		Bar      int
		Position float64
		Value    string
	} `xml:"MasterTrack>Automations>Automation"`
	Tracks     []gpTrack     `xml:"Tracks>Track"`
	MasterBars []gpMasterBar `xml:"MasterBars>MasterBar"`
	Bars       []gpBar       `xml:"Bars>Bar"`
	Voices     []gpVoice     `xml:"Voices>Voice"`
	Beats      []gpBeat      `xml:"Beats>Beat"`
	Notes      []gpNote      `xml:"Notes>Note"`
	Rhythms    []gpRhythm    `xml:"Rhythms>Rhythm"`
}

// gpProperty is one of the named properties a staff, a beat or a note
// carries, with whichever of the value elements that property uses.
type gpProperty struct {
	Name      string    `xml:"name,attr"`
	Enable    *struct{} `xml:"Enable"`
	Fret      string    `xml:"Fret"`
	String    string    `xml:"String"`
	Number    string    `xml:"Number"`
	Pitches   string    `xml:"Pitches"`
	Flags     string    `xml:"Flags"`
	Float     string    `xml:"Float"`
	HType     string    `xml:"HType"`
	Direction string    `xml:"Direction"`
	Items     []struct {
		ID   string `xml:"id,attr"`
		Name string `xml:"name,attr"`
	} `xml:"Items>Item"`
}

type gpTrack struct {
	ID            string `xml:"id,attr"`
	Name          string
	InstrumentSet struct {
		Type     string
		Elements []struct {
			Articulations []struct {
				OutputMidiNumber int
			} `xml:"Articulations>Articulation"`
		} `xml:"Elements>Element"`
	}
	Transpose struct {
		Chromatic, Octave int
	}
	Staves  []gpStaff `xml:"Staves>Staff"`
	Program []int     `xml:"Sounds>Sound>MIDI>Program"`
	Lyrics  struct {
		Dispatched string `xml:"dispatched,attr"`
		Lines      []struct {
			Text   string
			Offset int
		} `xml:"Line"`
	}
}

type gpStaff struct {
	Properties []gpProperty `xml:"Properties>Property"`
}

type gpMasterBar struct {
	Key struct {
		AccidentalCount int
		Mode            string
	}
	Time   string
	Bars   string
	Repeat *struct {
		Start string `xml:"start,attr"`
		End   string `xml:"end,attr"`
		Count int    `xml:"count,attr"`
	}
	AlternateEndings string
	Section          *struct{ Letter, Text string }
	Fermatas         []struct {
		Offset string
	} `xml:"Fermatas>Fermata"`
	Directions *struct {
		Jumps  []string `xml:"Jump"`
		Target []string `xml:"Target"`
	}
	TripletFeel string
	FreeTime    *struct{}
}

type gpBar struct {
	ID      string `xml:"id,attr"`
	Clef    string
	Voices  string
	Ottavia string
}

type gpVoice struct {
	ID    string `xml:"id,attr"`
	Beats string
}

type gpBeat struct {
	ID         string `xml:"id,attr"`
	GraceNotes string
	Dynamic    string
	Rhythm     struct {
		Ref string `xml:"ref,attr"`
	}
	Notes      string
	FreeText   string
	Tremolo    string
	Fadding    string
	Hairpin    string
	Wah        string
	Arpeggio   string
	Chord      string
	Ottavia    string
	Golpe      string
	Rasgueado  string
	Whammy     *struct{}
	Lyrics     []string     `xml:"Lyrics>Line"`
	Properties []gpProperty `xml:"Properties>Property"`
}

type gpNote struct {
	ID  string `xml:"id,attr"`
	Tie *struct {
		Origin      string `xml:"origin,attr"`
		Destination string `xml:"destination,attr"`
	}
	Vibrato                string
	LetRing                *struct{}
	AntiAccent             string
	Accent                 int
	Trill                  string
	LeftFingering          string
	InstrumentArticulation int
	Properties             []gpProperty `xml:"Properties>Property"`
}

type gpRhythm struct {
	ID              string `xml:"id,attr"`
	NoteValue       string
	AugmentationDot *struct {
		Count int `xml:"count,attr"`
	}
	PrimaryTuplet *struct {
		Num int `xml:"num,attr"`
		Den int `xml:"den,attr"`
	}
}

func props(ps []gpProperty) map[string]gpProperty {
	out := make(map[string]gpProperty, len(ps))
	for _, p := range ps {
		out[p.Name] = p
	}
	return out
}

func ids(s string) []string { return strings.Fields(s) }

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

func atof(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}

/* ---------- into a song ---------- */

// noteValues is the denominator each written value is.
var noteValues = map[string]int{
	"DoubleWhole": 1, "Whole": 1, "Half": 2, "Quarter": 4, "Eighth": 8,
	"16th": 16, "32nd": 32, "64th": 64, "128th": 128,
}

// dynamicFigures is the binary format's dynamic figure for each marking,
// which is what the builder reads.
var dynamicFigures = map[string]int{
	"PPP": 1, "PP": 2, "P": 3, "MP": 4, "MF": 5, "F": 6, "FF": 7, "FFF": 8,
}

// harmonicKinds is the binary format's harmonic figure for each kind.
var harmonicKinds = map[string]int{
	"Natural": 1, "Artificial": 2, "Tap": 3, "Pinch": 4, "Semi": 5,
}

// fingers is the left hand's fingers as the binary format numbers them.
var fingers = map[string]int{"P": 0, "I": 1, "M": 2, "A": 3, "C": 4}

func songOf(d *gpif, b *builder) *song {
	sg := &song{
		version:   7,
		title:     strings.TrimSpace(d.Score.Title),
		subtitle:  strings.TrimSpace(d.Score.SubTitle),
		artist:    strings.TrimSpace(d.Score.Artist),
		album:     strings.TrimSpace(d.Score.Album),
		words:     strings.TrimSpace(d.Score.Words),
		music:     strings.TrimSpace(d.Score.Music),
		copyright: strings.TrimSpace(d.Score.Copyright),
		tempo:     120,
	}
	if sg.music == "" {
		sg.music = strings.TrimSpace(d.Score.WordsAndMusic)
	}

	bars := map[string]*gpBar{}
	for i := range d.Bars {
		bars[d.Bars[i].ID] = &d.Bars[i]
	}
	voices := map[string]*gpVoice{}
	for i := range d.Voices {
		voices[d.Voices[i].ID] = &d.Voices[i]
	}
	beats := map[string]*gpBeat{}
	for i := range d.Beats {
		beats[d.Beats[i].ID] = &d.Beats[i]
	}
	notes := map[string]*gpNote{}
	for i := range d.Notes {
		notes[d.Notes[i].ID] = &d.Notes[i]
	}
	rhythms := map[string]*gpRhythm{}
	for i := range d.Rhythms {
		rhythms[d.Rhythms[i].ID] = &d.Rhythms[i]
	}

	// The speed: the first is the score's, the rest changes at their bars.
	tempoAt := map[int]int{}
	for _, a := range d.Automations {
		if a.Type != "Tempo" {
			continue
		}
		bpm := tempoOf(a.Value)
		if bpm <= 0 {
			continue
		}
		if a.Bar == 0 && a.Position == 0 {
			sg.tempo = bpm
		}
		if a.Position != 0 {
			b.miss("speed change partway through a bar, put at its head",
				"speed changes partway through a bar, put at their heads")
		}
		tempoAt[a.Bar] = bpm
	}

	// What every track shares, bar by bar.
	for mi, mb := range d.MasterBars {
		h := header{}
		h.num, h.den = 4, 4
		if n, dd, ok := strings.Cut(mb.Time, "/"); ok {
			h.num, h.den = atoi(n), atoi(dd)
		}
		k := mb.Key.AccidentalCount
		h.key = &k
		if mi == 0 {
			sg.key = k
		}
		if mb.Repeat != nil {
			h.repeatOpen = mb.Repeat.Start == "true"
			if mb.Repeat.End == "true" {
				h.repeatClose = mb.Repeat.Count
				if h.repeatClose < 1 {
					h.repeatClose = 2
				}
			}
		}
		for _, e := range ids(mb.AlternateEndings) {
			if n := atoi(e); n >= 1 && n <= 8 {
				h.alt |= 1 << (n - 1)
			}
		}
		if s := mb.Section; s != nil {
			h.marker = strings.TrimSpace(s.Text)
			if h.marker == "" {
				h.marker = strings.TrimSpace(s.Letter)
			}
		}
		if mb.Directions != nil {
			n := len(mb.Directions.Jumps) + len(mb.Directions.Target)
			for i := 0; i < n; i++ {
				b.miss("segno, coda or jump", "segnos, codas and jumps")
			}
		}
		if mb.FreeTime != nil {
			b.miss("bar in free time", "bars in free time")
		}
		sg.headers = append(sg.headers, h)
	}

	lyricsGiven := false
	for ti, gt := range d.Tracks {
		t := track{name: strings.TrimSpace(gt.Name), frets: 24, channel: 1}
		t.percussion = gt.InstrumentSet.Type == "drumKit"
		if t.percussion {
			t.channel = 10
		}
		if len(gt.Program) > 0 {
			t.program = gt.Program[0]
		}
		t.staff = !t.percussion && !frettedType(gt.InstrumentSet.Type)
		t.chromatic, t.octave = gt.Transpose.Chromatic, gt.Transpose.Octave
		if len(gt.Staves) > 1 {
			b.miss("second staff of a track", "second staves of tracks")
		}
		chords := map[string]string{}
		if len(gt.Staves) > 0 {
			sp := props(gt.Staves[0].Properties)
			// The file lists the strings lowest first; the song wants them
			// as the tab draws them, highest first.
			pitches := strings.Fields(sp["Tuning"].Pitches)
			for i := len(pitches) - 1; i >= 0; i-- {
				t.strings = append(t.strings, atoi(pitches[i]))
			}
			if n := atoi(sp["FretCount"].Number); n > 0 {
				t.frets = n
			}
			t.capo = atoi(sp["CapoFret"].Fret)
			for _, name := range []string{"DiagramCollection", "ChordCollection"} {
				for _, it := range sp[name].Items {
					if _, ok := chords[it.ID]; !ok {
						chords[it.ID] = it.Name
					}
				}
			}
		}
		if len(t.strings) == 0 {
			t.strings = []int{64, 59, 55, 50, 45, 40}
		}
		// A drum's notes are written on one string: the builder places
		// them by key, not by string.
		var kit []int
		for _, el := range gt.InstrumentSet.Elements {
			for _, a := range el.Articulations {
				kit = append(kit, a.OutputMidiNumber)
			}
		}

		// The words: handed out beat by beat, or as a line from a bar.
		perBeat := gt.Lyrics.Dispatched == "true"
		if !perBeat && !lyricsGiven {
			for _, l := range gt.Lyrics.Lines {
				if strings.TrimSpace(l.Text) == "" {
					continue
				}
				sg.lyricTrack = ti + 1
				sg.lyrics = append(sg.lyrics, lyricLine{from: l.Offset + 1, text: l.Text})
				lyricsGiven = true
			}
		}

		feel := ""
		for mi, mb := range d.MasterBars {
			barIDs := ids(mb.Bars)
			var m measure
			if ti >= len(barIDs) {
				t.measures = append(t.measures, m)
				continue
			}
			bar := bars[barIDs[ti]]
			if bar == nil {
				t.measures = append(t.measures, m)
				continue
			}
			if mi == 0 && bar.Clef == "F4" {
				t.bassClef = true
			}
			if bar.Ottavia != "" {
				b.miss("octave line", "octave lines")
			}
			for vi, vid := range ids(bar.Voices) {
				if vid == "-1" {
					if vi == 0 {
						m.voices = append(m.voices, nil)
					}
					continue
				}
				v := voices[vid]
				if v == nil {
					continue
				}
				out := beatsOf(v, beats, notes, rhythms, &t, kit, chords, perBeat, b)
				if vi == 0 && len(out) > 0 {
					// The bar's speed, its feel and its pauses go on the
					// first voice of the first track, as the binary
					// versions write them.
					if bpm, ok := tempoAt[mi]; ok && ti == 0 {
						out[0].tempo = bpm
					}
					if f := feelOf(mb.TripletFeel); f != feel && ti == 0 {
						out[0].feel = f
						if f == "" {
							out[0].feel = "straight"
						}
					}
					holdAt(out, mb, b)
				}
				m.voices = append(m.voices, out)
			}
			feel = feelOf(mb.TripletFeel)
			t.measures = append(t.measures, m)
		}
		sg.tracks = append(sg.tracks, t)
	}
	return sg
}

// frettedTypes are the instruments Guitar Pro 7 names that are played on
// strings and frets, and so are written as tab. "ukulele" is among them for
// more than the ukulele: Songsterr's exports file a nylon-string guitar as
// one. Everything else — a piano, a voice, a synth bass, a cello — is
// written on a staff, whatever strings the file gives it.
var frettedTypes = map[string]bool{
	"electricGuitar": true, "steelGuitar": true, "nylonGuitar": true,
	"acousticGuitar": true, "classicalGuitar": true, "jazzGuitar": true,
	"electricBass": true, "acousticBass": true, "fretlessBass": true,
	"ukulele": true, "banjo": true, "mandolin": true, "sitar": true,
	"bouzouki": true, "lute": true, "dobro": true, "pedalSteel": true,
}

func frettedType(kind string) bool {
	return frettedTypes[kind] || strings.HasSuffix(kind, "Guitar")
}

// tempoOf reads a tempo automation, "69 2": a number and what it counts —
// 1 eighths, 2 quarters, 3 dotted quarters, 4 halves, 5 dotted halves —
// as quarters a minute.
func tempoOf(v string) int {
	f := strings.Fields(v)
	if len(f) == 0 {
		return 0
	}
	bpm := atof(f[0])
	unit := 2
	if len(f) > 1 {
		unit = atoi(f[1])
	}
	switch unit {
	case 1:
		bpm /= 2
	case 3:
		bpm *= 1.5
	case 4:
		bpm *= 2
	case 5:
		bpm *= 3
	}
	return int(math.Round(bpm))
}

// feelOf is a triplet feel in words, as it is printed over the bar.
func feelOf(f string) string {
	switch f {
	case "Triplet8th":
		return "triplet feel (eighths)"
	case "Triplet16th":
		return "triplet feel (sixteenths)"
	case "Dotted8th":
		return "dotted feel (eighths)"
	case "Dotted16th":
		return "dotted feel (sixteenths)"
	case "Scottish8th":
		return "Scotch snap (eighths)"
	case "Scottish16th":
		return "Scotch snap (sixteenths)"
	}
	return ""
}

// holdAt puts the bar's fermatas on the beats they stand over. The file
// says where in the bar each is, as a fraction of a whole note.
func holdAt(out []beat, mb gpMasterBar, b *builder) {
	for _, f := range mb.Fermatas {
		want := fraction(f.Offset)
		at := 0.0
		put := false
		for i := range out {
			if math.Abs(at-want) < 1e-6 {
				out[i].fermata, put = true, true
				break
			}
			at += lengthOf(out[i])
		}
		if !put {
			b.miss("fermata between beats", "fermatas between beats")
		}
	}
}

func fraction(s string) float64 {
	n, d, ok := strings.Cut(strings.TrimSpace(s), "/")
	if !ok {
		return atof(s)
	}
	den := atof(d)
	if den == 0 {
		return 0
	}
	return atof(n) / den
}

// lengthOf is how long a beat lasts, as a fraction of a whole note.
func lengthOf(bt beat) float64 {
	if bt.dur <= 0 {
		return 0
	}
	l := 1 / float64(bt.dur)
	if bt.dot {
		l *= 1.5
	}
	if bt.dot2 {
		l *= 1.75
	}
	actual, normal := tupletOf(bt.tuplet)
	if bt.normal > 0 && bt.tuplet > 0 {
		actual, normal = bt.tuplet, bt.normal
	}
	if actual > 0 {
		l = l * float64(normal) / float64(actual)
	}
	return l
}

// beatsOf reads one voice of one bar.
//
// Grace notes are beats of their own in this format, flagged as before or
// on the beat, where the binary versions hang them on the note they lead
// to. So they are held back and hung on the next beat's note on the same
// string.
func beatsOf(v *gpVoice, beats map[string]*gpBeat, notes map[string]*gpNote,
	rhythms map[string]*gpRhythm, t *track, kit []int, chords map[string]string,
	perBeat bool, b *builder) []beat {

	var out []beat
	var graces []note
	var graceOnBeat bool
	var graceDur int
	for _, bid := range ids(v.Beats) {
		gb := beats[bid]
		if gb == nil {
			continue
		}
		bt := beat{tempo: -1, dur: 4}
		if r := rhythms[gb.Rhythm.Ref]; r != nil {
			if d, ok := noteValues[r.NoteValue]; ok {
				bt.dur = d
			}
			if r.NoteValue == "DoubleWhole" {
				b.miss("double whole note, read as a whole", "double whole notes, read as whole notes")
			}
			if r.AugmentationDot != nil {
				switch r.AugmentationDot.Count {
				case 1:
					bt.dot = true
				case 2:
					bt.dot2 = true
				}
			}
			if pt := r.PrimaryTuplet; pt != nil && pt.Num > 0 && pt.Den > 0 {
				bt.tuplet = pt.Num
				if a, n := tupletOf(pt.Num); a == 0 || n != pt.Den {
					bt.normal = pt.Den
				}
			}
		}
		bp := props(gb.Properties)
		bt.text = strings.TrimSpace(gb.FreeText)
		if c := strings.TrimSpace(gb.Chord); c != "" {
			if name := chords[c]; name != "" {
				bt.chord = &chord{name: name}
			}
		}
		switch bp["Brush"].Direction {
		case "Down":
			bt.stroke = 1
		case "Up":
			bt.stroke = 2
		}
		switch bp["PickStroke"].Direction {
		case "Up":
			bt.pick = 1
		case "Down":
			bt.pick = 2
		}
		bt.slap = bp["Slapped"].Enable != nil
		bt.pop = bp["Popped"].Enable != nil
		bt.whammy = bp["WhammyBar"].Enable != nil || gb.Whammy != nil
		bt.rasguedo = gb.Rasgueado != ""
		switch gb.Fadding {
		case "":
		case "FadeIn":
			bt.fadeIn = true
		default:
			b.miss("fade out or volume swell", "fade outs and volume swells")
		}
		if gb.Hairpin != "" {
			b.miss("hairpin", "hairpins")
		}
		if gb.Wah != "" {
			b.miss("wah", "wahs")
		}
		if gb.Ottavia != "" {
			b.miss("octave line", "octave lines")
		}
		if gb.Golpe != "" {
			b.miss("golpe", "golpes")
		}
		if gb.Arpeggio != "" && bt.stroke == 0 {
			// An arpeggio is a slow brush, and drawn the same.
			if gb.Arpeggio == "Down" {
				bt.stroke = 1
			} else {
				bt.stroke = 2
			}
		}
		if perBeat && len(gb.Lyrics) > 0 {
			bt.lyric = strings.TrimSpace(gb.Lyrics[0])
		}
		tremolo := 0
		switch strings.TrimSpace(gb.Tremolo) {
		case "":
		case "1/2":
			tremolo = 1
		case "1/4":
			tremolo = 2
		case "1/8":
			tremolo = 3
		default:
			b.miss("tremolo picking at a speed gscore does not write",
				"tremolo picking at speeds gscore does not write")
		}
		velocity := dynamicFigures[gb.Dynamic]

		for _, nid := range ids(gb.Notes) {
			gn := notes[nid]
			if gn == nil {
				continue
			}
			n := noteOf(gn, t, kit, b)
			n.velocity = velocity
			n.tremolo = tremolo
			if n.tapped {
				bt.tap = true
			}
			bt.notes = append(bt.notes, n.note)
		}
		bt.rest = len(bt.notes) == 0

		// A grace note takes no time: it is held for the beat it leads to.
		if gb.GraceNotes != "" && !bt.rest {
			graces = append(graces, bt.notes...)
			graceOnBeat = gb.GraceNotes == "OnBeat"
			graceDur = bt.dur
			continue
		}
		if len(graces) > 0 {
			for _, g := range graces {
				put := false
				for i := range bt.notes {
					if bt.notes[i].str == g.str && bt.notes[i].grace == nil {
						gr := &grace{fret: g.fret, dead: g.dead, onBeat: graceOnBeat, duration: 1}
						if graceDur >= 32 {
							gr.duration = 3
						}
						switch {
						case g.slide == 1 || g.slide == 2:
							gr.transition = 1
						case g.bend != nil:
							gr.transition = 2
						case g.hammer:
							gr.transition = 3
						}
						bt.notes[i].grace = gr
						put = true
						break
					}
				}
				if !put {
					b.miss("grace note with no note after it on its string",
						"grace notes with no note after them on their strings")
				}
			}
			graces = nil
		}
		out = append(out, bt)
	}
	if len(graces) > 0 {
		b.miss("grace note at the end of a bar", "grace notes at the ends of bars")
	}
	return out
}

// gpNoteRead is a note as read, with what belongs to its beat.
type gpNoteRead struct {
	note
	tapped bool
}

func noteOf(gn *gpNote, t *track, kit []int, b *builder) gpNoteRead {
	np := props(gn.Properties)
	n := note{finger: -1, str: 1}
	if t.percussion {
		// Which instrument of the kit, by its place in the kit's list;
		// the key it sounds is the key it is.
		key := 0
		if a := gn.InstrumentArticulation; a >= 0 && a < len(kit) {
			key = kit[a]
		}
		if key == 0 {
			key = atoi(np["Midi"].Number)
		}
		n.fret = key
	} else {
		n.fret = atoi(np["Fret"].Fret)
		// Strings are numbered from the lowest, nought first; the song
		// numbers them from the top of the tab, one first.
		n.str = len(t.strings) - atoi(np["String"].String)
	}
	if gn.Tie != nil && gn.Tie.Destination == "true" {
		n.tied = true
	}
	n.dead = np["Muted"].Enable != nil
	n.palmMute = np["PalmMuted"].Enable != nil
	n.ghost = gn.AntiAccent != ""
	n.staccato = gn.Accent&1 != 0
	n.heavy = gn.Accent&4 != 0
	n.accent = gn.Accent&8 != 0
	n.letRing = gn.LetRing != nil
	n.vib = gn.Vibrato != ""
	n.hammer = np["HopoOrigin"].Enable != nil
	if f, ok := fingers[strings.TrimSpace(gn.LeftFingering)]; ok {
		n.finger = f
	}

	if flags := atoi(np["Slide"].Flags); flags != 0 {
		switch {
		case flags&1 != 0:
			n.slide = 1
		case flags&2 != 0:
			n.slide = 2
		case flags&4 != 0:
			n.slide = 3
		case flags&8 != 0:
			n.slide = 4
		case flags&16 != 0:
			n.slide = -1
		case flags&32 != 0:
			n.slide = -2
		default:
			b.miss("pick scrape", "pick scrapes")
		}
	}

	if np["Bended"].Enable != nil {
		origin := atof(np["BendOriginValue"].Float)
		middle := atof(np["BendMiddleValue"].Float)
		dest := atof(np["BendDestinationValue"].Float)
		bd := &bend{kind: 1, value: int(dest), peak: int(middle)}
		switch {
		case origin > 0 && dest < origin:
			bd.kind, bd.value = 5, int(origin)
		case origin > 0:
			bd.kind, bd.value = 4, int(origin)
		case dest == 0 && middle > 0:
			bd.kind, bd.value = 2, int(middle)
		}
		n.bend = bd
	}

	if np["Harmonic"].Enable != nil || np["HarmonicType"].HType != "" {
		if k, ok := harmonicKinds[np["HarmonicType"].HType]; ok {
			n.harmonic = k
		} else {
			b.miss("harmonic of a kind gscore does not write",
				"harmonics of kinds gscore does not write")
		}
	}
	if tr := strings.TrimSpace(gn.Trill); tr != "" {
		n.trill = &trill{fret: atoi(tr)}
	}
	return gpNoteRead{note: n, tapped: np["Tapped"].Enable != nil}
}
