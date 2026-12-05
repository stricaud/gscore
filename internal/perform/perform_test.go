/*
 * perform_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Music played near the beat, written on it.
 */

package perform

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

var (
	quarter   = model.Duration{Num: 1, Den: 4}
	eighth    = model.Duration{Num: 1, Den: 8}
	sixteenth = model.Duration{Num: 1, Den: 16}
)

// at120 is a take at a quarter = 120 on a grid of sixteenths: a beat is half
// a second, and a step an eighth of a second.
var at120 = Options{BPM: 120, Unit: quarter, Grid: sixteenth}

// say writes events as they would be read aloud: each as its keys or "rest",
// and its start and length in steps.
func say(events []Event) string {
	var out []string
	for _, e := range events {
		what := "rest"
		if len(e.Keys) > 0 {
			var ks []string
			for _, k := range e.Keys {
				ks = append(ks, fmt.Sprint(k))
			}
			what = strings.Join(ks, "+")
		}
		out = append(out, fmt.Sprintf("%s@%d/%d", what, e.At, e.Dur))
	}
	return strings.Join(out, " ")
}

func TestNotesPlayedNearTheBeatAreWrittenOnIt(t *testing.T) {
	// Four quarters, each a little early or late and lifted before the next.
	got := Quantize([]Played{
		{60, 0.02, 0.45}, {62, 0.48, 0.93}, {64, 1.03, 1.44}, {65, 1.49, 1.98},
	}, at120)
	if s := say(got); s != "60@0/4 62@4/4 64@8/4 65@12/4" {
		t.Errorf("four quarters came out as %s", s)
	}
}

func TestKeysTogetherAreAChordAndSilenceBeforeIsARest(t *testing.T) {
	// A beat of nothing, then a triad with the fingers landing a few
	// hundredths apart, held for a half note.
	got := Quantize([]Played{
		{64, 0.51, 1.5}, {60, 0.49, 1.47}, {67, 0.53, 1.52},
	}, at120)
	if s := say(got); s != "rest@0/4 60+64+67@4/8" {
		t.Errorf("came out as %s", s)
	}
}

func TestOnlyASilenceOfABeatIsARest(t *testing.T) {
	// A staccato quarter — held for a sixteenth — is still a quarter.
	short := Quantize([]Played{{60, 0, 0.12}, {62, 0.5, 0.95}}, at120)
	if s := say(short); s != "60@0/4 62@4/4" {
		t.Errorf("a staccato quarter came out as %s", s)
	}
	// Held for a beat and then a beat of silence: a quarter and a rest.
	rest := Quantize([]Played{{60, 0, 0.48}, {62, 1.0, 1.45}}, at120)
	if s := say(rest); s != "60@0/4 rest@4/4 62@8/4" {
		t.Errorf("a quarter and a rest came out as %s", s)
	}
	// Half a beat of silence is a note lifted early, not a rest.
	half := Quantize([]Played{{60, 0, 0.5}, {62, 0.75, 1.2}}, at120)
	if s := say(half); s != "60@0/6 62@6/4" {
		t.Errorf("half a beat of silence came out as %s", s)
	}
}

func TestOverlappingNotesAreWrittenOneAfterAnother(t *testing.T) {
	// Legato with the fingers overlapping: each lasts until the next.
	got := Quantize([]Played{{60, 0, 0.6}, {62, 0.5, 1.1}, {64, 1.0, 1.5}}, at120)
	if s := say(got); s != "60@0/4 62@4/4 64@8/4" {
		t.Errorf("came out as %s", s)
	}
}

func TestATakeOfNothingIsNothing(t *testing.T) {
	if got := Quantize(nil, at120); got != nil {
		t.Errorf("nothing came out as %s", say(got))
	}
	if got := Quantize([]Played{{60, 0, 1}}, Options{}); got != nil {
		t.Errorf("a take with no tempo came out as %s", say(got))
	}
}

// meter is bars of one meter, counted in one beat.
type meter struct{ bar, beat model.Duration }

func (m meter) Length(int) model.Duration { return m.bar }
func (m meter) Beat(int) model.Duration   { return m.beat }

var fourFour = meter{model.Duration{Num: 1, Den: 1}, quarter}

// read writes bars as they would be read: each piece its length, keys and
// ties, with a bar line between bars.
func read(bars [][]Piece) string {
	var out []string
	for _, bar := range bars {
		var ps []string
		for _, p := range bar {
			s := p.Dur.String()
			if len(p.Keys) == 0 {
				s = "r" + s
			}
			if p.TiedBack {
				s = "~" + s
			}
			if p.TiedOn {
				s += "~"
			}
			ps = append(ps, s)
		}
		out = append(out, strings.Join(ps, " "))
	}
	return strings.Join(out, " | ")
}

func TestATakeIsWrittenIntoBarsAndTiedOverTheBarline(t *testing.T) {
	// A half note, then a whole note starting on the third beat: half of it
	// in this bar and half tied into the next, which is then filled out.
	events := []Event{{At: 0, Dur: 8, Keys: []int{60}}, {At: 8, Dur: 16, Keys: []int{62}}}
	got := read(Lay(events, sixteenth, fourFour))
	if got != "1/2 1/2~ | ~1/2 r1/2" {
		t.Errorf("written as %s", got)
	}
}

func TestALengthIsSpelledAlongTheBeats(t *testing.T) {
	// An eighth, then a quarter that starts off the beat: it is written
	// up to the beat and tied, the way a syncopation is read.
	events := []Event{{At: 0, Dur: 2, Keys: []int{60}}, {At: 2, Dur: 4, Keys: []int{62}},
		{At: 6, Dur: 10, Keys: []int{64}}}
	got := read(Lay(events, sixteenth, fourFour))
	if got != "1/8 1/8~ ~1/8 1/8~ ~1/2" {
		t.Errorf("written as %s", got)
	}
	// Three beats from the second beat are one dotted half.
	if got := read(Lay([]Event{{At: 0, Dur: 4}, {At: 4, Dur: 12, Keys: []int{60}}}, sixteenth, fourFour)); got != "r1/4 3/4" {
		t.Errorf("three beats from the second are %s", got)
	}
	// In 6/8, counted in dotted quarters, a note of a whole bar is one
	// dotted half and a note across the middle is tied at it.
	six := meter{model.Duration{Num: 3, Den: 4}, model.Duration{Num: 3, Den: 8}}
	if got := read(Lay([]Event{{At: 0, Dur: 12, Keys: []int{60}}}, sixteenth, six)); got != "3/4" {
		t.Errorf("a bar of 6/8 is %s", got)
	}
	if got := read(Lay([]Event{{At: 0, Dur: 2, Keys: []int{60}}, {At: 2, Dur: 6, Keys: []int{62}}, {At: 8, Dur: 4, Keys: []int{64}}}, sixteenth, six)); got != "1/8 1/4~ ~1/8 1/4" {
		t.Errorf("across the middle of 6/8 is %s", got)
	}
}

func TestPlayedToWrittenEndToEnd(t *testing.T) {
	// Twinkle, played a little loosely at 120: C C G G A A G-.
	played := []Played{
		{60, 0.01, 0.4}, {60, 0.52, 0.9}, {67, 0.99, 1.4}, {67, 1.51, 1.9},
		{69, 2.02, 2.4}, {69, 2.49, 2.9}, {67, 3.0, 3.95},
	}
	got := read(Lay(Quantize(played, at120), sixteenth, fourFour))
	if got != "1/4 1/4 1/4 1/4 | 1/4 1/4 1/2" {
		t.Errorf("Twinkle was written as %s", got)
	}
}

func TestALineOfMelodyIsNeverAChord(t *testing.T) {
	// A voice scooping up into each note: a short slide a semitone under
	// it, landing on the same step as the note it leads to.
	sung := []Played{
		{58, 0.0, 0.04}, {60, 0.03, 0.46},
		{63, 0.49, 0.53}, {64, 0.52, 0.95},
	}
	line := at120
	line.Line = true
	if s := say(Quantize(sung, line)); s != "60@0/4 64@4/4" {
		t.Errorf("a voice came out as %s", s)
	}
	// From a keyboard the same timings are chords, as they would be.
	if s := say(Quantize(sung, at120)); s != "58+60@0/4 63+64@4/4" {
		t.Errorf("a keyboard came out as %s", s)
	}
}
