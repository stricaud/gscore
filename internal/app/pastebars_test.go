/*
 * pastebars_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

/*
 * Music copied with a barline in it comes back with the barline in it.
 *
 * The clipboard held a flat list of notes and paste poured the lot into the
 * one bar it was asked for: two bars of four quarters came back as eight
 * quarters inside a bar of four, which is not a bar. Reported as "when I
 * paste it does not paste the bar", about a passage picked up across a
 * barline.
 *
 * So the clipboard remembers where the barlines fell and paste puts them
 * back: one bar of the copy to each bar from the cursor on.
 */

// barsOfQuarters writes n bars of four quarter notes, each bar a step higher
// than the last so that every note can be told from every other.
func barsOfQuarters(h *harness, n int) {
	h.t.Helper()
	for m := 0; m < n; m++ {
		for i := 0; i < 4; i++ {
			h.note(0, m, m*2+i, "quarter")
		}
	}
}

// barsAsWritten is what each bar of the first staff holds, as written.
func barsAsWritten(h *harness) []string {
	h.t.Helper()
	var out []string
	for _, m := range h.app.score.Parts[0].Measures {
		var bar []string
		for _, el := range m.Voices[0].Elements {
			switch e := el.(type) {
			case *model.Note:
				bar = append(bar, e.Pitch.String())
			case *model.Rest:
				bar = append(bar, "rest")
			default:
				bar = append(bar, fmt.Sprintf("%T", el))
			}
		}
		out = append(out, strings.Join(bar, " "))
	}
	return out
}

func TestTwoBarsCopiedPasteAsTwoBars(t *testing.T) {
	h := newHarness(t)
	barsOfQuarters(h, 4)
	was := barsAsWritten(h)

	h.post("/api/copy?sel=0:0:0,0:0:1,0:0:2,0:0:3,0:1:0,0:1:1,0:1:2,0:1:3")
	h.post("/api/paste?part=0&measure=2&at=0")

	got := barsAsWritten(h)
	if len(got) != 4 {
		t.Fatalf("%d bars after pasting two over two, want 4: %q", len(got), got)
	}
	if got[2] != was[0] || got[3] != was[1] {
		t.Errorf("bars 3 and 4 are %q and %q, want %q and %q",
			got[2], got[3], was[0], was[1])
	}
	if got[0] != was[0] || got[1] != was[1] {
		t.Errorf("the bars copied from changed: %q", got[:2])
	}
}

// The copy says how many bars it holds, so the editor can say so too.
func TestACopySaysHowManyBarsItHolds(t *testing.T) {
	h := newHarness(t)
	barsOfQuarters(h, 2)

	one := h.post("/api/copy?sel=0:0:0,0:0:1")
	if n, _ := one["bars"].(float64); n != 1 {
		t.Errorf("a run inside one bar says %v bars", one["bars"])
	}
	two := h.post("/api/copy?sel=0:0:3,0:1:0")
	if n, _ := two["bars"].(float64); n != 2 {
		t.Errorf("a run across a barline says %v bars", two["bars"])
	}
}

// A run inside one bar is a run of notes and lands as one, wherever it is
// put: nothing here may turn an ordinary copy into a bar.
func TestARunInsideOneBarPastesAsARun(t *testing.T) {
	h := newHarness(t)
	barsOfQuarters(h, 3)

	h.post("/api/copy?sel=0:0:0,0:0:1")
	h.post("/api/paste?part=0&measure=2&at=2")

	got := barsAsWritten(h)
	// The two notes went in at the third place of bar 3 and took the place
	// of the two that were there. The bar is still a bar.
	if n := len(strings.Fields(got[2])); n != 4 {
		t.Errorf("bar 3 holds %d notes after pasting two into it: %q", n, got[2])
	}
	if len(got) != 3 {
		t.Errorf("%d bars, want the three there were: %q", len(got), got)
	}
}

// Picked up across a barline halfway through each bar, it lands halfway
// through each bar: the barline is where it was, not the notes either side
// of it shuffled into one.
func TestAPassageAcrossABarlineKeepsTheBarline(t *testing.T) {
	h := newHarness(t)
	barsOfQuarters(h, 4)
	was := barsAsWritten(h)

	h.post("/api/copy?sel=0:0:2,0:0:3,0:1:0,0:1:1")
	h.post("/api/paste?part=0&measure=2&at=0")

	got := barsAsWritten(h)
	firstTwo := strings.Fields(was[0])[2:]
	nextTwo := strings.Fields(was[1])[:2]
	if w := strings.Join(append(firstTwo, strings.Fields(was[2])[2:]...), " "); got[2] != w {
		t.Errorf("bar 3 is %q, want %q", got[2], w)
	}
	if w := strings.Join(append(nextTwo, strings.Fields(was[3])[2:]...), " "); got[3] != w {
		t.Errorf("bar 4 is %q, want %q", got[3], w)
	}
}

// Pasting near the end makes the bars it needs rather than piling up in the
// last one.
func TestPastingBarsPastTheEndMakesThem(t *testing.T) {
	h := newHarness(t)
	barsOfQuarters(h, 3)

	h.post("/api/copy?sel=0:0:0,0:0:1,0:0:2,0:0:3,0:1:0,0:1:1,0:1:2,0:1:3")
	h.post("/api/paste?part=0&measure=2&at=0")

	got := barsAsWritten(h)
	if len(got) < 4 {
		t.Fatalf("%d bars after pasting two at the last one: %q", len(got), got)
	}
	for i := 2; i < 4; i++ {
		if n := len(strings.Fields(got[i])); n != 4 {
			t.Errorf("bar %d holds %d notes: %q", i+1, n, got[i])
		}
	}
}

/*
 * And a run of bars can be picked up in the first place.
 *
 * The band over a bar took one bar and had no way to say any more, so a
 * passage — which is almost never one bar — had to be picked up note by
 * note. Reported as "I want to be able to select multiple bars, here there
 * is only one".
 */

func TestARunOfBarsIsEmptiedTogether(t *testing.T) {
	h := newHarness(t)
	barsOfQuarters(h, 4)

	out := h.post("/api/clearmeasure?part=0&measure=1&to=2")
	if n, _ := out["bars"].(float64); n != 2 {
		t.Errorf("emptying bars 2 to 3 cleared %v of them", out["bars"])
	}
	got := barsAsWritten(h)
	for _, i := range []int{1, 2} {
		if got[i] != "" && got[i] != "rest" {
			t.Errorf("bar %d still holds %q", i+1, got[i])
		}
	}
	if got[0] == "" || got[3] == "" {
		t.Errorf("the bars either side were emptied too: %q", got)
	}
}

// One bar is a run of one, so the old request still means what it did.
func TestEmptyingOneBarStillEmptiesOne(t *testing.T) {
	h := newHarness(t)
	barsOfQuarters(h, 3)

	h.post("/api/clearmeasure?part=0&measure=1")
	got := barsAsWritten(h)
	if got[1] != "" && got[1] != "rest" {
		t.Errorf("bar 2 still holds %q", got[1])
	}
	if got[0] == "" || got[2] == "" {
		t.Errorf("a neighbour was emptied too: %q", got)
	}
}

/*
 * And music copied from two lines of one staff is two lines.
 *
 * The clipboard held a flat list and paste poured it into whichever line the
 * pen was on, so a bar of a piano part came back with both hands in the
 * upper voice: the rests of one line sitting among the notes of the other,
 * at the wrong height because the height a rest is drawn at depends on which
 * line it belongs to. Reported as "I copied bar 23 in 24 as they are the
 * same, however the output was different. I had to move the rest down."
 */

// lineAsWritten is what one line of music of one bar holds.
func lineAsWritten(h *harness, measure, voice int) []string {
	h.t.Helper()
	m := h.app.score.Parts[0].Measures[measure]
	if voice >= len(m.Voices) {
		return nil
	}
	var out []string
	for _, el := range m.Voices[voice].Elements {
		switch e := el.(type) {
		case *model.Note:
			out = append(out, e.Pitch.String())
		case *model.Rest:
			out = append(out, fmt.Sprintf("rest(%d)", e.Lift))
		default:
			out = append(out, fmt.Sprintf("%T", el))
		}
	}
	return out
}

// twoLines writes a bar of a staff two voices share, in the shape of the one
// that was reported: a rest and a note in the upper line, two notes under
// them in the lower.
func twoLines(h *harness, measure int) {
	h.t.Helper()
	h.post(fmt.Sprintf(
		"/api/insert?part=0&measure=%d&at=-1&step=4&dur=half&kind=rest", measure))
	h.post(fmt.Sprintf(
		"/api/insert?part=0&measure=%d&at=-1&step=6&dur=half&kind=note", measure))
	for i := 0; i < 2; i++ {
		h.post(fmt.Sprintf(
			"/api/insert?part=0&measure=%d&at=-1&voice=1&step=%d&dur=half&kind=note",
			measure, i))
	}
}

func TestABarOfTwoLinesPastesAsTwoLines(t *testing.T) {
	h := newHarness(t)
	twoLines(h, 0)
	h.note(0, 1, 4, "whole")

	// The rest has been put where the writer wanted it, which is the thing
	// that made the difference visible.
	rest := h.app.score.Parts[0].Measures[0].Voices[0].Elements[0].(*model.Rest)
	rest.Lift = -4

	// A whole bar, as clicking its band gives it: every element of every
	// line, in the order the bar is played.
	h.post("/api/copy?sel=0:0:0,0:0:1/0,0:0:1,0:0:1/1")
	h.post("/api/paste?part=0&measure=1&at=0")

	for _, v := range []int{0, 1} {
		was, got := lineAsWritten(h, 0, v), lineAsWritten(h, 1, v)
		if len(got) != len(was) {
			t.Errorf("line %d: copied %v and got %v", v+1, was, got)
			continue
		}
		for i := range was {
			if got[i] != was[i] {
				t.Errorf("line %d: copied %v and got %v", v+1, was, got)
				break
			}
		}
	}
}

// Where a rest was put by hand comes with it: the copy is of the music as
// written, and that includes what the writer said about it.
func TestWhereARestWasPutIsCopiedWithIt(t *testing.T) {
	h := newHarness(t)
	h.post("/api/insert?part=0&measure=0&at=-1&step=4&dur=whole&kind=rest")
	h.note(0, 1, 4, "whole")
	h.app.score.Parts[0].Measures[0].Voices[0].Elements[0].(*model.Rest).Lift = -3

	h.post("/api/copy?sel=0:0:0")
	h.post("/api/paste?part=0&measure=1&at=0")

	rest, ok := h.app.score.Parts[0].Measures[1].Voices[0].Elements[0].(*model.Rest)
	if !ok {
		t.Fatalf("the copy came back as %T",
			h.app.score.Parts[0].Measures[1].Voices[0].Elements[0])
	}
	if rest.Lift != -3 {
		t.Errorf("the copied rest is lifted %d, want -3", rest.Lift)
	}
}

// A copy of one line of music still goes wherever the pen is, which is how a
// phrase is moved from one voice to the other.
func TestACopyOfOneLineGoesWhereThePenIs(t *testing.T) {
	h := newHarness(t)
	h.note(0, 0, 4, "half")
	h.note(0, 0, 6, "half")
	h.note(0, 1, 4, "whole")

	h.post("/api/copy?sel=0:0:0,0:0:1")
	h.post("/api/paste?part=0&measure=1&at=0&voice=1")

	if got := lineAsWritten(h, 1, 1); len(got) != 2 {
		t.Errorf("the second line of bar 2 holds %v, want the two copied notes", got)
	}
	if got := lineAsWritten(h, 1, 0); len(got) != 1 {
		t.Errorf("the first line of bar 2 holds %v, want the note that was there", got)
	}
}

// The copy says how many lines of music it holds, as it says how many bars.
func TestACopySaysHowManyLinesItHolds(t *testing.T) {
	h := newHarness(t)
	twoLines(h, 0)

	one := h.post("/api/copy?sel=0:0:0,0:0:1")
	if n, _ := one["voices"].(float64); n != 1 {
		t.Errorf("a run of one line says %v lines", one["voices"])
	}
	two := h.post("/api/copy?sel=0:0:0,0:0:1/0")
	if n, _ := two["voices"].(float64); n != 2 {
		t.Errorf("a copy across two lines says %v lines", two["voices"])
	}
}

// Bars picked up on two staves paste as two staves.
//
// The clipboard laid every bar of a copy end to end down the one staff the
// cursor was on, so a bar of treble and the bar of bass under it came back
// as two bars of treble. Reported as "when I paste it pastes on the
// different staves position from our selection".
func TestBarsOfTwoStavesPasteAsTwoStaves(t *testing.T) {
	h := newHarness(t)
	h.post("/api/addstaff?instrument=piano&clef=bass")
	for m := 0; m < 2; m++ {
		for i := 0; i < 4; i++ {
			h.note(0, m, 6+m*2+i, "quarter")
			h.note(1, m, m*2+i, "quarter")
		}
	}
	// Bar by bar down the top staff and then down the one below, which is
	// the order a set of bars is spelt in.
	d := h.post("/api/copy?sel=0:0:0,0:0:1,0:0:2,0:0:3,0:1:0,0:1:1,0:1:2,0:1:3," +
		"1:0:0,1:0:1,1:0:2,1:0:3,1:1:0,1:1:1,1:1:2,1:1:3")
	if got := d["bars"]; got != float64(2) {
		t.Errorf("two bars on two staves copied as %v bars", got)
	}
	h.post("/api/paste?part=0&measure=2&at=0")

	for part := 0; part < 2; part++ {
		for m := 0; m < 2; m++ {
			ms := h.app.score.Parts[part].Measures
			if len(ms) <= m+2 {
				t.Fatalf("staff %d has %d bars after the paste", part+1, len(ms))
			}
			var got []string
			for _, el := range ms[m+2].Voices[0].Elements {
				if n, ok := el.(*model.Note); ok {
					got = append(got, n.Pitch.String())
				}
			}
			var want []string
			for _, el := range ms[m].Voices[0].Elements {
				if n, ok := el.(*model.Note); ok {
					want = append(want, n.Pitch.String())
				}
			}
			if strings.Join(got, " ") != strings.Join(want, " ") {
				t.Errorf("staff %d bar %d: copied %v and got %v", part+1, m+1, want, got)
			}
		}
	}
}

// A copy of two staves pasted on the bottom staff has nowhere to put its
// second staff; the first still lands.
func TestAStaffWithNothingUnderItTakesWhatFits(t *testing.T) {
	h := newHarness(t)
	h.post("/api/addstaff?instrument=piano&clef=bass")
	for i := 0; i < 4; i++ {
		h.note(0, 0, 6+i, "quarter")
		h.note(1, 0, i, "quarter")
	}
	h.post("/api/copy?sel=0:0:0,0:0:1,0:0:2,0:0:3,1:0:0,1:0:1,1:0:2,1:0:3")
	d := h.post("/api/paste?part=1&measure=1&at=0")
	if got := d["pasted"]; got != float64(4) {
		t.Errorf("pasted %v notes onto the bottom staff, wanted the 4 of the top staff of the copy", got)
	}
	bass := h.app.score.Parts[1].Measures
	if len(bass) < 2 || len(bass[1].Voices[0].Elements) != 4 {
		t.Fatalf("the bottom staff's second bar is not the four notes of the copy's top staff")
	}
	if n := bass[1].Voices[0].Elements[0].(*model.Note); n.Pitch.String() != h.app.score.Parts[0].Measures[0].Voices[0].Elements[0].(*model.Note).Pitch.String() {
		t.Errorf("the bottom staff got %s, not the top staff's first note", n.Pitch.String())
	}
}

/*
 * A bar copied whole is copied with the clef it opens with.
 *
 * Bars picked up across a change of clef — a passage that drops into the
 * bass clef — came back as notes only, read in whatever clef stood where
 * they were put: "I made a selection but the key has not been captured".
 */

// clefsWritten is the change of clef at the head of each bar of the first
// staff, "-" where there is none.
func clefsWritten(h *harness) string {
	h.t.Helper()
	var out []string
	for _, m := range h.app.score.Parts[0].Measures {
		if m.Clef == nil {
			out = append(out, "-")
			continue
		}
		out = append(out, m.Clef.String())
	}
	return strings.Join(out, " ")
}

func TestABarCopiedWholeBringsItsClef(t *testing.T) {
	h := newHarness(t)
	barsOfQuarters(h, 6)
	// Bar two drops into the bass clef and bar three comes back out of it.
	bass, treble := model.Bass, model.Treble
	h.app.score.Parts[0].Measures[1].Clef = &bass
	h.app.score.Parts[0].Measures[2].Clef = &treble

	// Bars one and two, whole, over bars four and five.
	h.post("/api/copy?sel=0:0:0,0:0:1,0:0:2,0:0:3,0:1:0,0:1:1,0:1:2,0:1:3")
	h.post("/api/paste?part=0&measure=3&at=0")

	// Bar five opens in the bass clef as the copy's second bar does, and
	// bar six, which nothing was pasted into, is given back the clef it
	// was being read in.
	if got, want := clefsWritten(h), "- bass treble - bass treble"; got != want {
		t.Fatalf("the clefs at the heads of the bars are %q, want %q (in force: %v)",
			got, want, h.app.score.Parts[0].Clefs())
	}
}

// The clef the copy brings ends with the copy: pasted into a passage in
// another clef, the music after it is read as it was.
func TestTheCopysClefEndsWithTheCopy(t *testing.T) {
	h := newHarness(t)
	barsOfQuarters(h, 6)
	bass := model.Bass
	h.app.score.Parts[0].Measures[5].Clef = &bass
	was := h.app.score.Parts[0].Clefs()

	// The bass-clef bar, pasted over bar two of a treble passage.
	h.post("/api/copy?sel=0:5:0,0:5:1,0:5:2,0:5:3")
	h.post("/api/paste?part=0&measure=1&at=0")

	now := h.app.score.Parts[0].Clefs()
	if now[1] != model.Bass {
		t.Errorf("the bar pasted is read in %v, want the bass clef it was copied with", now[1])
	}
	for _, bar := range []int{0, 2, 3, 4, 5} {
		if now[bar] != was[bar] {
			t.Errorf("bar %d is read in %v after the paste and was in %v", bar+1, now[bar], was[bar])
		}
	}
	// Pasted where the music is already in that clef, it writes no sign.
	h.post("/api/paste?part=0&measure=5&at=0")
	if got := clefsWritten(h); !strings.HasSuffix(got, " bass") || strings.Count(got, "bass") != 2 {
		t.Errorf("after pasting it over itself the signs are %q", got)
	}
}

// Part of a bar is notes, and brings no clef: the sign belongs to the bar.
func TestPartOfABarBringsNoClef(t *testing.T) {
	h := newHarness(t)
	barsOfQuarters(h, 4)
	bass := model.Bass
	h.app.score.Parts[0].Measures[1].Clef = &bass

	h.post("/api/copy?sel=0:1:0,0:1:1")
	h.post("/api/paste?part=0&measure=3&at=0")
	if got, want := clefsWritten(h), "- bass - -"; got != want {
		t.Errorf("two notes of a bar brought its clef with them: %q, want %q", got, want)
	}
}

// And the clef travels to another gscore with the rest of the copy.
func TestTheClefTravelsBetweenGscores(t *testing.T) {
	h := newHarness(t)
	clip := &clipboard{
		elements: []model.Element{&model.Note{
			Pitch: model.Pitch{Step: model.StepC, Octave: 3}, Dur: model.Duration{Num: 1, Den: 1}}},
		where: []clipAt{{bar: 0}},
		clefs: map[clipBar]model.Clef{{bar: 0, staff: 0}: model.Bass},
	}
	data, err := encodeClip(clip, h.app)
	if err != nil {
		t.Fatal(err)
	}
	back, err := h.app.decodeClip(data)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := back.clefs[clipBar{0, 0}]; !ok || got != model.Bass {
		t.Errorf("the clef came across as %v (%v)", got, ok)
	}
}

/*
 * Music pasted onto another instrument's staff sounds as it did.
 *
 * What a staff holds is what its player reads, and a B flat trumpet reads a
 * tone above what it sounds. A trumpet's bar pasted as it stands onto the
 * flute's staff was the same notes on the page and a tone too high in the
 * air: "I have a staff for trumpet and I want to copy/paste for the flute;
 * however it needs transposition."
 */

// trumpetAndFlute is a B flat trumpet over a flute, the trumpet's first bar
// written C D E F as it reads them — which sounds B flat C D E flat.
func trumpetAndFlute(h *harness) {
	h.t.Helper()
	s := h.app.score
	trumpet := s.Parts[0]
	trumpet.Name = "B♭ Trumpet"
	trumpet.Transpose = model.Transposition{Diatonic: -1, Chromatic: -2}
	flute := *trumpet
	flute.Name, flute.Transpose = "Flute", model.Transposition{}
	flute.Key = model.KeySignature{Fifths: -2}
	flute.Measures = nil
	for range trumpet.Measures {
		flute.Measures = append(flute.Measures, &model.Measure{Voices: []*model.Voice{{}}})
	}
	s.Parts = append(s.Parts, &flute)
	for i := 0; i < 4; i++ {
		h.note(0, 0, i, "quarter")
	}
}

func pitchesOn(h *harness, part, measure int) string {
	h.t.Helper()
	var out []string
	for _, el := range h.app.score.Parts[part].Measures[measure].Voices[0].Elements {
		if n, ok := el.(*model.Note); ok {
			out = append(out, n.Pitch.String())
		}
	}
	return strings.Join(out, " ")
}

func TestMusicPastedOntoAnotherInstrumentSoundsTheSame(t *testing.T) {
	h := newHarness(t)
	trumpetAndFlute(h)
	written := pitchesOn(h, 0, 0)

	h.post("/api/copy?sel=0:0:0,0:0:1,0:0:2,0:0:3")
	got := h.post("/api/paste?part=1&measure=0&at=0")
	if got["transposed"] != true {
		t.Errorf("the paste does not say the music was written out again: %v", got)
	}
	// A major second lower for the flute, note for note.
	trumpet, flute := h.app.score.Parts[0], h.app.score.Parts[1]
	ft := flute.Measures[0].Voices[0].Elements
	if len(ft) < 4 {
		t.Fatalf("the flute's bar holds %d things", len(ft))
	}
	for i, el := range trumpet.Measures[0].Voices[0].Elements {
		read := el.(*model.Note).Pitch
		wantSound := trumpet.Transpose.Apply(read)
		if got := ft[i].(*model.Note).Pitch; got.MIDI() != wantSound.MIDI() || got.Step != wantSound.Step {
			t.Errorf("note %d: the trumpet reads %v and sounds %v; the flute was given %v", i+1, read, wantSound, got)
		}
	}
	if pitchesOn(h, 0, 0) != written {
		t.Errorf("copying from the trumpet changed it: %s", pitchesOn(h, 0, 0))
	}

	// And back again: the flute's bar given to the trumpet is what the
	// trumpet had.
	h.post("/api/copy?sel=1:0:0,1:0:1,1:0:2,1:0:3")
	h.post("/api/paste?part=0&measure=1&at=0")
	if got := pitchesOn(h, 0, 1); got != written {
		t.Errorf("from the flute back to the trumpet: %s, want %s", got, written)
	}
}

// Between two staves read the same way nothing moves, and nothing is said.
func TestAPasteOnTheSameInstrumentMovesNothing(t *testing.T) {
	h := newHarness(t)
	trumpetAndFlute(h)
	h.post("/api/copy?sel=0:0:0,0:0:1,0:0:2,0:0:3")
	got := h.post("/api/paste?part=0&measure=1&at=0")
	if _, said := got["transposed"]; said {
		t.Errorf("a trumpet's bar pasted on the trumpet's staff was called transposed: %v", got)
	}
	if a, b := pitchesOn(h, 0, 0), pitchesOn(h, 0, 1); a != b {
		t.Errorf("the copy reads %s and the original %s", b, a)
	}
}

// A drum's staff has no heights to move: what is pasted onto one is left
// as it was, and so is what is copied from one.
func TestAPasteOntoADrumStaffIsLeftAlone(t *testing.T) {
	h := newHarness(t)
	trumpetAndFlute(h)
	h.app.score.Parts[1].Clef = model.Percussion
	written := pitchesOn(h, 0, 0)
	h.post("/api/copy?sel=0:0:0,0:0:1,0:0:2,0:0:3")
	got := h.post("/api/paste?part=1&measure=0&at=0")
	if _, said := got["transposed"]; said || pitchesOn(h, 1, 0) != written {
		t.Errorf("onto a drum staff: %v, now %s", got, pitchesOn(h, 1, 0))
	}
}

// And who was reading the copy travels to another gscore with it.
func TestTheReadingTravelsBetweenGscores(t *testing.T) {
	h := newHarness(t)
	clip := &clipboard{
		elements: []model.Element{&model.Note{
			Pitch: model.Pitch{Step: model.StepC, Octave: 5}, Dur: model.Duration{Num: 1, Den: 1}}},
		where: []clipAt{{bar: 0}},
		reads: map[int]model.Transposition{0: {Diatonic: -1, Chromatic: -2}},
	}
	data, err := encodeClip(clip, h.app)
	if err != nil {
		t.Fatal(err)
	}
	back, err := h.app.decodeClip(data)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := back.reads[0]; !ok || got != (model.Transposition{Diatonic: -1, Chromatic: -2}) {
		t.Errorf("the reading came across as %+v (%v)", got, ok)
	}
}
