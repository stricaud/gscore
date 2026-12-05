/*
 * movements_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A work in several movements is one file: the first where a score has
 * always been, so that a file of one score is what it always was and an
 * older gscore opening a work finds its first movement, and the others
 * beside it in order.
 */

package gscore

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// work is scores called these, each with one note that says which it is.
func work(titles ...string) []*model.Score {
	var out []*model.Score
	for i, title := range titles {
		s := model.NewScore()
		s.Identity.Title = title
		s.Parts[0].Measures[0].Voices[0].Elements = []model.Element{
			&model.Note{Pitch: model.Pitch{Step: model.Step(i % 7), Octave: 4},
				Dur: model.Duration{Num: 1, Den: 1}},
		}
		out = append(out, s)
	}
	return out
}

func titlesOf(scores []*model.Score) string {
	var out []string
	for _, s := range scores {
		step := s.Parts[0].Measures[0].Voices[0].Elements[0].(*model.Note).Pitch.Step
		out = append(out, s.Identity.Title+"="+string("CDEFGAB"[step]))
	}
	return strings.Join(out, " ")
}

func TestTheMovementsOfAWorkAreOneFile(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteAll(&buf, work("Kyrie", "Gloria", "Credo"), nil); err != nil {
		t.Fatal(err)
	}
	got, _, err := ReadAllWithPassword(bytes.NewReader(buf.Bytes()), "")
	if err != nil {
		t.Fatal(err)
	}
	if s := titlesOf(got); s != "Kyrie=C Gloria=D Credo=E" {
		t.Errorf("read back as %s", s)
	}
	// Read as one score, it is the first: which is what a gscore from
	// before there were movements makes of it.
	one, _, err := Read(bytes.NewReader(buf.Bytes()))
	if err != nil || one.Identity.Title != "Kyrie" {
		t.Errorf("read as one score it is %v, %v", one, err)
	}
	// And the first is where a score has always been.
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if s := strings.Join(names, " "); s != "META-INF/format.json score.json movements/02.json movements/03.json" {
		t.Errorf("the file holds %s", s)
	}
}

func TestAFileOfOneScoreIsWhatItAlwaysWas(t *testing.T) {
	var one, all bytes.Buffer
	scores := work("Alone")
	if err := Write(&one, scores[0], nil); err != nil {
		t.Fatal(err)
	}
	if err := WriteAll(&all, scores, nil); err != nil {
		t.Fatal(err)
	}
	for _, buf := range []*bytes.Buffer{&one, &all} {
		zr, _ := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		for _, f := range zr.File {
			if strings.HasPrefix(f.Name, "movements/") {
				t.Errorf("a file of one score holds %s", f.Name)
			}
		}
		got, _, err := ReadAllWithPassword(bytes.NewReader(buf.Bytes()), "")
		if err != nil || len(got) != 1 {
			t.Errorf("read back as %d scores, %v", len(got), err)
		}
	}
	if err := WriteAll(&all, nil, nil); err == nil {
		t.Error("a work of no movements was written")
	}
}

func TestALockedWorkKeepsAllItsMovementsUnderTheOneLock(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteAllEncrypted(&buf, work("Kyrie", "Gloria"), nil, "sesame"); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(buf.Bytes(), []byte("Gloria")) {
		t.Error("the second movement is in the clear")
	}
	if _, _, err := ReadAllWithPassword(bytes.NewReader(buf.Bytes()), ""); err == nil {
		t.Error("it opened with no password")
	}
	got, _, err := ReadAllWithPassword(bytes.NewReader(buf.Bytes()), "sesame")
	if err != nil || titlesOf(got) != "Kyrie=C Gloria=D" {
		t.Errorf("with the password it reads %s, %v", titlesOf(got), err)
	}
}

func TestAMovementThatCannotBeReadDoesNotLoseTheOthers(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteAll(&buf, work("One", "Two", "Three"), nil); err != nil {
		t.Fatal(err)
	}
	// The same file with its second movement spoiled.
	zr, _ := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	var spoiled bytes.Buffer
	zw := zip.NewWriter(&spoiled)
	for _, f := range zr.File {
		w, _ := zw.Create(f.Name)
		if f.Name == "movements/02.json" {
			w.Write([]byte("{ this is not a score"))
			continue
		}
		b, _ := readAll(f)
		w.Write(b)
	}
	zw.Close()

	got, _, err := ReadAllWithPassword(bytes.NewReader(spoiled.Bytes()), "")
	if titlesOf(got) != "One=C Three=E" {
		t.Errorf("what was kept is %s", titlesOf(got))
	}
	var partial *PartialError
	if pe, ok := err.(*PartialError); !ok {
		t.Fatalf("it was read as %v", err)
	} else {
		partial = pe
	}
	if len(partial.Lost) != 1 || !strings.Contains(partial.Lost[0], "movement 2") {
		t.Errorf("what is said is %q", partial.Lost)
	}
}
