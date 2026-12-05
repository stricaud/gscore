/*
 * notes_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A passage played into the microphone, read back as notes and when they
 * started: a melody, legato and detached, a note played twice, and claps.
 */

package recording

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

const testRate = 48000

// tone is a note as somebody plays it, with a quick attack, a little
// vibrato and a release; silence where hz is nought.
type tone struct {
	hz, seconds float64
}

// played makes a recording of tones one after another, over a quiet room.
func played(tones ...tone) []int16 {
	var out []int16
	seed := uint32(1)
	ph := 0.0
	for _, tn := range tones {
		n := int(tn.seconds * testRate)
		for i := 0; i < n; i++ {
			seed = seed*1664525 + 1013904223
			room := (float64(seed>>16)/65536 - 0.5) * 0.002
			v := room
			if tn.hz > 0 {
				t := float64(i) / testRate
				vib := tn.hz * (1 + 0.003*math.Sin(2*math.Pi*5*t))
				ph += 2 * math.Pi * vib / testRate
				env := math.Min(1, t/0.012) * math.Min(1, (tn.seconds-t)/0.02)
				v += 0.4 * env * (math.Sin(ph) + 0.3*math.Sin(2*ph))
			}
			out = append(out, int16(v*32767))
		}
	}
	return out
}

func said(notes []Heard) string {
	var out []string
	for _, n := range notes {
		out = append(out, fmt.Sprintf("%d@%.2f-%.2f", n.Key, n.On, n.Off))
	}
	return strings.Join(out, " ")
}

// near says each note is the key and starts within 25 ms of when it did.
func near(t *testing.T, got []Heard, keys []int, ons []float64) {
	t.Helper()
	if len(got) != len(keys) {
		t.Fatalf("heard %d notes, want %d: %s", len(got), len(keys), said(got))
	}
	for i := range keys {
		if got[i].Key != keys[i] || math.Abs(got[i].On-ons[i]) > 0.025 {
			t.Errorf("note %d is %d at %.3f, want %d at %.3f (all: %s)",
				i+1, got[i].Key, got[i].On, keys[i], ons[i], said(got))
		}
	}
}

func TestAMelodyIsHeardNoteByNote(t *testing.T) {
	// Detached: C5 D5 E5 G5, each a quarter at 120 with a breath between.
	got := Notes(played(tone{0, 0.3}, tone{523.25, 0.4}, tone{0, 0.1}, tone{587.33, 0.4},
		tone{0, 0.1}, tone{659.26, 0.4}, tone{0, 0.1}, tone{783.99, 0.4}, tone{0, 0.3}), testRate)
	near(t, got, []int{72, 74, 76, 79}, []float64{0.3, 0.8, 1.3, 1.8})
	if got[0].Off < 0.6 || got[0].Off > 0.75 {
		t.Errorf("the first note ends at %.2f", got[0].Off)
	}
}

func TestALegatoLineIsHeardWhereThePitchMoves(t *testing.T) {
	// No breath at all: the pitch changes and that is the only sign.
	got := Notes(played(tone{0, 0.2}, tone{440, 0.5}, tone{493.88, 0.5}, tone{554.37, 0.5}, tone{0, 0.2}), testRate)
	if len(got) != 3 || got[0].Key != 69 || got[1].Key != 71 || got[2].Key != 73 {
		t.Fatalf("heard %s", said(got))
	}
	if math.Abs(got[1].On-0.7) > 0.04 || math.Abs(got[2].On-1.2) > 0.04 {
		t.Errorf("the changes are at %.3f and %.3f, want 0.7 and 1.2", got[1].On, got[2].On)
	}
}

func TestANotePlayedTwiceIsTwoNotes(t *testing.T) {
	// A4, a breath of 30 ms, A4 again: the rise is what says so.
	got := Notes(played(tone{0, 0.2}, tone{440, 0.45}, tone{0, 0.03}, tone{440, 0.45}, tone{0, 0.2}), testRate)
	near(t, got, []int{69, 69}, []float64{0.2, 0.68})
}

func TestARoomWithNothingInItHasNoNotes(t *testing.T) {
	if got := Notes(played(tone{0, 1.5}), testRate); len(got) != 0 {
		t.Errorf("heard %s in an empty room", said(got))
	}
	if got := Notes(nil, testRate); got != nil {
		t.Errorf("heard %s in nothing", said(got))
	}
}

func TestClapsAreHeardWhenTheyHappen(t *testing.T) {
	// Four claps, half a second apart: a burst of noise each, gone in a
	// tenth of a second.
	var x []int16
	seed := uint32(9)
	for c := 0; c < 4; c++ {
		gap := 0.3
		if c > 0 {
			gap = 0.4
		}
		for i := 0; i < int(gap*testRate); i++ {
			seed = seed*1664525 + 1013904223
			x = append(x, int16((float64(seed>>16)/65536-0.5)*60))
		}
		for i := 0; i < int(0.1*testRate); i++ {
			seed = seed*1664525 + 1013904223
			env := math.Exp(-float64(i) / testRate / 0.02)
			x = append(x, int16((float64(seed>>16)/65536-0.5)*2*20000*env))
		}
	}
	got := Onsets(x, testRate)
	want := []float64{0.3, 0.8, 1.3, 1.8}
	if len(got) != len(want) {
		t.Fatalf("heard claps at %v, want %v", got, want)
	}
	if testing.Verbose() {
		t.Logf("claps at %v", got)
	}
	for i := range want {
		if math.Abs(got[i]-want[i]) > 0.012 {
			t.Errorf("clap %d at %.3f, want %.3f", i+1, got[i], want[i])
		}
	}
}

// A note sung on the line between two keys, with vibrato across it, is one
// note: read reading by reading it was a run of short alternating ones.
func TestANoteBetweenTwoKeysIsOneNote(t *testing.T) {
	// 540 Hz is nearly a quarter-tone under C sharp 5, and the vibrato
	// swings it across the line to C.
	var x []int16
	ph := 0.0
	for i := 0; i < int(1.5*testRate); i++ {
		tm := float64(i) / testRate
		hz := 540 * (1 + 0.012*math.Sin(2*math.Pi*5.5*tm))
		ph += 2 * math.Pi * hz / testRate
		env := 0.0
		if tm > 0.2 && tm < 1.3 {
			env = math.Min(1, (tm-0.2)/0.012) * math.Min(1, (1.3-tm)/0.02)
		}
		x = append(x, int16(0.4*env*math.Sin(ph)*32767))
	}
	got := Notes(x, testRate)
	if len(got) != 1 || (got[0].Key != 72 && got[0].Key != 73) {
		t.Errorf("heard %s", said(got))
	}
}

// A voice slides up into a note and falls away from it at the end, through
// the keys under it: one note, and not the keys it passed on the way.
func TestASlideIntoANoteIsPartOfTheNote(t *testing.T) {
	var x []int16
	ph := 0.0
	for i := 0; i < int(1.4*testRate); i++ {
		tm := float64(i) / testRate
		hz, env := 0.0, 0.0
		switch {
		case tm >= 0.2 && tm < 0.32: // a scoop from a minor third under
			f := (tm - 0.2) / 0.12
			hz = 370 + (440-370)*f
			env = math.Min(1, (tm-0.2)/0.02)
		case tm >= 0.32 && tm < 1.0:
			hz, env = 440*(1+0.004*math.Sin(2*math.Pi*5.5*tm)), 1
		case tm >= 1.0 && tm < 1.1: // and falling off the end
			f := (tm - 1.0) / 0.1
			hz, env = 440-60*f, 1-f
		}
		if hz > 0 {
			ph += 2 * math.Pi * hz / testRate
		}
		x = append(x, int16(0.4*env*math.Sin(ph)*32767))
	}
	got := Notes(x, testRate)
	if len(got) != 1 || got[0].Key != 69 {
		t.Fatalf("heard %s", said(got))
	}
	if math.Abs(got[0].On-0.2) > 0.03 {
		t.Errorf("the note starts at %.3f, where the voice did at 0.2", got[0].On)
	}
}
