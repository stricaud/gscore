/*
 * tempocirca_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package gscore

import (
	"bytes"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// A metronome mark in brackets, and one marked "c.", stay so through a save
// and a load: "Moderato (♩ = c. 108)" came back as "Moderato ♩ = 108".
func TestTheBracketsAndTheCircaSurviveTheFile(t *testing.T) {
	s := model.NewScore()
	q := model.Duration{Num: 1, Den: 4}
	s.Tempo = model.Tempo{Text: "Moderato", BPM: 108, Unit: q, Parens: true, Circa: true}
	p := s.Parts[0]
	p.Measures = append(p.Measures, &model.Measure{
		Voices: []*model.Voice{{}},
		Tempo:  &model.Tempo{Text: "Joyously!", BPM: 120, Unit: q, Parens: true},
	})

	var buf bytes.Buffer
	if err := Write(&buf, s, nil); err != nil {
		t.Fatal(err)
	}
	back, _, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if tm := back.Tempo; !tm.Parens || !tm.Circa || tm.Text != "Moderato" {
		t.Errorf("the opening tempo came back as %+v", tm)
	}
	got := back.Parts[0].Measures[len(back.Parts[0].Measures)-1].Tempo
	if got == nil || !got.Parens || got.Circa {
		t.Errorf("the change of speed came back as %+v", got)
	}
}
