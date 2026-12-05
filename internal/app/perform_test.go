//go:build !js

/*
 * perform_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A take played against the click, written into a staff: from the start of
 * the bar the cursor is in, over what was there, with bars added where it
 * runs on, as the player reads it, and undone in one.
 */

package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/perform"
)

func sendTake(t *testing.T, h *harness, doc takeDoc) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(doc)
	rec := httptest.NewRecorder()
	h.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/perform", bytes.NewReader(body)))
	return rec
}

// takeBars is a staff's bars as letters and lengths, for reading.
func takeBars(p *model.Part, voice int) string {
	var out []string
	for _, m := range p.Measures {
		var els []string
		if voice < len(m.Voices) {
			for _, el := range m.Voices[voice].Elements {
				s := ""
				switch e := el.(type) {
				case *model.Note:
					s = e.Pitch.String()
					if e.TieStart {
						s += "~"
					}
				case *model.Chord:
					var ps []string
					for _, n := range e.Notes {
						ps = append(ps, n.Pitch.String())
					}
					s = "[" + strings.Join(ps, " ") + "]"
				case *model.Rest:
					s = "r"
				}
				els = append(els, s+el.Duration().String())
			}
		}
		out = append(out, strings.Join(els, " "))
	}
	return strings.Join(out, " | ")
}

func TestATakeIsWrittenFromTheCursorsBar(t *testing.T) {
	h := newHarness(t)
	// Twinkle at 120, a little loose, the last note held over the barline.
	rec := sendTake(t, h, takeDoc{
		BPM: 120, Unit: "1/4", Grid: "1/16",
		Notes: []perform.Played{
			{Key: 60, On: 0.01, Off: 0.4}, {Key: 60, On: 0.52, Off: 0.9},
			{Key: 67, On: 0.99, Off: 1.4}, {Key: 67, On: 1.51, Off: 1.9},
			{Key: 69, On: 2.02, Off: 2.4}, {Key: 69, On: 2.49, Off: 2.9},
			{Key: 67, On: 3.0, Off: 4.4}, {Key: 64, On: 4.5, Off: 4.9},
			{Key: 60, On: 4.99, Off: 5.47}, {Key: 64, On: 4.99, Off: 5.48}, {Key: 67, On: 5.0, Off: 5.46},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("answered %d: %s", rec.Code, rec.Body.String())
	}
	got := takeBars(h.app.score.Parts[0], 0)
	want := "C41/4 C41/4 G41/4 G41/4 | A41/4 A41/4 G4~1/2 | G41/4 E41/4 [C4 E4 G4]1/4 r1/4"
	if got != want {
		t.Errorf("written as\n  %s\nwant\n  %s", got, want)
	}
	var said map[string]any
	json.Unmarshal(rec.Body.Bytes(), &said)
	if said["bars"] != float64(3) || said["notes"] != float64(9) {
		t.Errorf("said %v", said)
	}

	// One Undo takes the whole take back.
	h.post("/api/undo")
	if p := h.app.score.Parts[0]; len(p.Measures) != 1 || takeBars(p, 0) != "r1/1" {
		t.Errorf("after undo the staff is %q, in %d bars", takeBars(p, 0), len(p.Measures))
	}
}

func TestATakeIsWrittenAsTheStaffReadsIt(t *testing.T) {
	h := newHarness(t)
	// A B flat trumpet in F major: concert C sounds a tone below what is
	// written, so it is written as D; and concert B flat is spelled flat.
	p := h.app.score.Parts[0]
	p.Transpose = model.Transposition{Diatonic: -1, Chromatic: -2}
	p.Key = model.KeySignature{Fifths: -1}
	rec := sendTake(t, h, takeDoc{
		BPM: 60, Unit: "1/4", Grid: "1/8",
		Notes: []perform.Played{{Key: 60, On: 0, Off: 0.9}, {Key: 68, On: 1, Off: 1.9}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("answered %d: %s", rec.Code, rec.Body.String())
	}
	if got := takeBars(p, 0); !strings.HasPrefix(got, "D41/4 Bb41/4") {
		t.Errorf("written as %s", got)
	}
}

func TestATakeRecordsOverWhatWasThereAndLeavesTheOtherLineAlone(t *testing.T) {
	h := newHarness(t)
	h.post("/api/addmeasure")
	h.post("/api/addmeasure")
	p := h.app.score.Parts[0]
	// Something in the second line of the second bar, and notes in the
	// first line of all three.
	for i := range p.Measures {
		p.Measures[i].Voices = []*model.Voice{{Elements: []model.Element{
			&model.Note{Pitch: model.Pitch{Step: model.StepB, Octave: 3}, Dur: model.Duration{Num: 1, Den: 1}},
		}}}
	}
	p.Measures[1].Voices = append(p.Measures[1].Voices, &model.Voice{Elements: []model.Element{
		&model.Note{Pitch: model.Pitch{Step: model.StepE, Octave: 3}, Dur: model.Duration{Num: 1, Den: 1}},
	}})
	rec := sendTake(t, h, takeDoc{Measure: 1, BPM: 120, Unit: "1/4", Grid: "1/16",
		Notes: []perform.Played{{Key: 72, On: 0, Off: 1.95}}})
	if rec.Code != http.StatusOK {
		t.Fatalf("answered %d: %s", rec.Code, rec.Body.String())
	}
	if got := takeBars(p, 0); got != "B31/1 | C51/1 | B31/1" {
		t.Errorf("the first line is %s", got)
	}
	if got := takeBars(p, 1); !strings.Contains(got, "E31/1") {
		t.Errorf("the second line is %s", got)
	}
}

func TestATakeThatSaysNothingIsRefused(t *testing.T) {
	h := newHarness(t)
	for _, doc := range []takeDoc{
		{BPM: 120, Unit: "1/4", Grid: "1/16"},
		{BPM: 0, Unit: "1/4", Grid: "1/16", Notes: []perform.Played{{Key: 60, Off: 1}}},
		{BPM: 120, Unit: "quarter", Grid: "1/16", Notes: []perform.Played{{Key: 60, Off: 1}}},
		{Part: 4, BPM: 120, Unit: "1/4", Grid: "1/16", Notes: []perform.Played{{Key: 60, Off: 1}}},
	} {
		if rec := sendTake(t, h, doc); rec.Code != http.StatusBadRequest {
			t.Errorf("%+v answered %d", doc, rec.Code)
		}
	}
}

func TestATakeIsPlayedAgainstTheClickOfItsBar(t *testing.T) {
	h := newHarness(t)
	h.app.score.Tempo = model.Tempo{BPM: 96, Unit: model.Duration{Num: 1, Den: 4}}
	h.app.score.Parts[0].Time = model.TimeSignature{Beats: 6, BeatValue: 8}
	rec := httptest.NewRecorder()
	h.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/perform?part=0&measure=0", nil))
	var got map[string]any
	json.Unmarshal(rec.Body.Bytes(), &got)
	// In 6/8 the click is the dotted quarter, twice a bar.
	if got["bpm"] != float64(96) || got["unit"] != "1/4" || got["beat"] != "3/8" || got["beats"] != float64(2) {
		t.Errorf("the click is %v", got)
	}
}
