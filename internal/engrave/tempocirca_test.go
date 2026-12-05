/*
 * tempocirca_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package engrave

import (
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// An approximate speed is printed as one: "Moderato (♩ = c. 108)", the
// way a band arrangement gives the speed of a song it did not set.
func TestAnApproximateSpeedSaysSo(t *testing.T) {
	texts := func(tm model.Tempo) string {
		s := numberedBars(model.Duration{Num: 1, Den: 1})
		s.Tempo = tm
		var out []string
		for _, t := range Engrave(s, DefaultOptions()).Texts {
			out = append(out, t.S)
		}
		return strings.Join(out, "|")
	}
	q := model.Duration{Num: 1, Den: 4}
	got := texts(model.Tempo{Text: "Moderato", BPM: 108, Unit: q, Parens: true, Circa: true})
	if !strings.Contains(got, "Moderato|(|= c. 108|)") {
		t.Errorf("the mark reads %q, want Moderato (♩ = c. 108)", got)
	}
	if got := texts(model.Tempo{Text: "Moderato", BPM: 108, Unit: q}); !strings.Contains(got, "= 108") ||
		strings.Contains(got, "c.") {
		t.Errorf("an exact speed reads %q", got)
	}
}
