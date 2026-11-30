/*
 * firstscore_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The guide to a first score: whether it comes up at the start, and the
 * things about the editor its steps are written against.
 */

package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// The guide comes up until somebody ticks the box that says not to, and
// that is remembered with the other settings.
func TestTheFirstScoreGuideIsShownUntilToldNotTo(t *testing.T) {
	h := newHarness(t)
	t.Cleanup(func() { h.post("/api/settings?firstScore=1") })
	shown := func() any {
		var got map[string]any
		if err := json.Unmarshal([]byte(h.get("/api/settings")), &got); err != nil {
			t.Fatal(err)
		}
		return got["firstScore"]
	}
	if shown() != true {
		t.Errorf("with nothing said the guide is %v, want shown", shown())
	}
	h.post("/api/settings?firstScore=0")
	if shown() != false || !loadSettings().NoFirstScore {
		t.Errorf("told not to, the guide is %v", shown())
	}
	// Something else set leaves it as it was.
	h.post("/api/settings?entrySound=1")
	if shown() != false {
		t.Error("another setting brought the guide back")
	}
	h.post("/api/settings?firstScore=1")
	if shown() != true || loadSettings().NoFirstScore {
		t.Errorf("asked for again, the guide is %v", shown())
	}
}

// What the guide's steps are checked against: the score as /api/contents
// tells it, written the way the guide says to write it. The page compares
// each bar with these words, so they are pinned here against the server
// that says them.
func TestTheFirstScoreIsReadBackAsTheGuideExpects(t *testing.T) {
	h := newHarness(t)
	h.post("/api/new")
	// A new score is one staff with nothing on it, which is what the
	// guide's first step waits for.
	if n := len(h.app.score.Parts); n != 1 {
		t.Fatalf("a new score has %d staves", n)
	}
	for _, m := range h.app.score.Parts[0].Measures {
		for _, v := range m.Voices {
			if len(v.Elements) != 0 {
				t.Fatalf("a new score already holds %d elements", len(v.Elements))
			}
		}
	}

	// Five flats, a grand staff, and the opening of Black and Tan Fantasy.
	h.app.mu.Lock()
	q, half, whole := model.Duration{Num: 1, Den: 4}, model.Duration{Num: 1, Den: 2}, model.Duration{Num: 1, Den: 1}
	p := func(st model.Step, alter, oct int) model.Pitch {
		return model.Pitch{Step: st, Alter: alter, Octave: oct}
	}
	chord := func(d model.Duration, ps ...model.Pitch) model.Element {
		c := &model.Chord{Dur: d}
		for _, x := range ps {
			c.Notes = append(c.Notes, &model.Note{Pitch: x, Dur: d})
		}
		return c
	}
	bar := func(els ...model.Element) *model.Measure {
		return &model.Measure{Voices: []*model.Voice{{Elements: els}}}
	}
	key := model.KeySignature{Fifths: -5, Mode: model.Major}
	right := h.app.score.Parts[0]
	right.Key = key
	right.Measures = []*model.Measure{
		bar(&model.Note{Pitch: p(model.StepF, 0, 4), Dur: q}),
		bar(chord(whole, p(model.StepD, -1, 4), p(model.StepF, 0, 4), p(model.StepB, -1, 4))),
		bar(chord(half, p(model.StepD, -1, 4), p(model.StepF, 0, 4)), &model.Rest{Dur: q},
			chord(q, p(model.StepD, -1, 4), p(model.StepF, 0, 4))),
		bar(chord(whole, p(model.StepF, 0, 4), p(model.StepB, -1, 4), p(model.StepD, -1, 5))),
	}
	h.app.mu.Unlock()

	var got struct {
		Staves []struct {
			Bars [][]struct {
				Pitch  string   `json:"pitch"`
				Length int      `json:"length"`
				Rest   bool     `json:"rest"`
				Chord  []string `json:"chord"`
				MIDI   int      `json:"midi"`
			} `json:"bars"`
		} `json:"staves"`
	}
	if err := json.Unmarshal([]byte(h.get("/api/contents")), &got); err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, b := range got.Staves[0].Bars {
		var words []string
		for _, n := range b {
			if n.Rest {
				words = append(words, "r/"+itoa(n.Length))
				continue
			}
			words = append(words, strings.Join(append([]string{n.Pitch}, n.Chord...), "+")+"/"+itoa(n.Length))
		}
		said = append(said, strings.Join(words, " "))
	}
	want := []string{"F4/4", "Db4+F4+Bb4/1", "Db4+F4/2 r/4 Db4+F4/4", "F4+Bb4+Db5/1"}
	if strings.Join(said, " | ") != strings.Join(want, " | ") {
		t.Errorf("the right hand is read back as\n   %s\nwant\n   %s",
			strings.Join(said, " | "), strings.Join(want, " | "))
	}
}
