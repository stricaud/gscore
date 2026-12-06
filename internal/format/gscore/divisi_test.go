/*
 * divisi_test.go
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

// A divided section's staff stays one through a save and a load. Lost, it
// came back as an ordinary staff, drawn as rests on every system of the
// score but the one the section divides on.
func TestADivisionSurvivesTheFile(t *testing.T) {
	s := model.NewScore()
	divided := *s.Parts[0]
	divided.Divisi = true
	s.Parts = append(s.Parts, &divided)

	var buf bytes.Buffer
	if err := Write(&buf, s, nil); err != nil {
		t.Fatal(err)
	}
	back, _, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Parts) != 2 || back.Parts[0].Divisi || !back.Parts[1].Divisi {
		var said []bool
		for _, p := range back.Parts {
			said = append(said, p.Divisi)
		}
		t.Errorf("the staves came back divisi %v, want [false true]", said)
	}
}
