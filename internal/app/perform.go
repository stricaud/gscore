/*
 * perform.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/stricaud/gscore/internal/model"
	"github.com/stricaud/gscore/internal/perform"
)

// Music played in time, written down.
//
// The page plays a click, counts in a bar, and notes every key that goes
// down and comes up against the first beat. What arrives here is that
// list; package perform says what it means and lays it into bars, and this
// writes the bars into the staff — from the start of the bar the cursor is
// in, over whatever that line of music held there, as a tape recorder
// records over a tape. One edit, so one Undo takes the whole take back.

// takeDoc is a take as the page sends it.
type takeDoc struct {
	Part    int `json:"part"`
	Measure int `json:"measure"`
	Voice   int `json:"voice"`
	// BPM and Unit are the click it was played against, and Grid the
	// finest note meant, as fractions of a whole note: "1/4", "1/16".
	BPM   float64          `json:"bpm"`
	Unit  string           `json:"unit"`
	Grid  string           `json:"grid"`
	Notes []perform.Played `json:"notes"`
	// Line says it is one line of melody — sung, whistled, through the
	// microphone — and so never a chord.
	Line bool `json:"line,omitempty"`
}

// partBars is a staff's bars from one onwards, as package perform asks
// about them.
type partBars struct {
	p     *model.Part
	first int
}

func (b partBars) Length(i int) model.Duration {
	if d := b.p.TimeAt(b.first + i).BarDuration(); !d.IsZero() {
		return d
	}
	return model.Duration{Num: 1, Den: 1}
}

// Beat is what a bar is counted in: the dotted value in compound time —
// three eighths to the beat in 6/8 — and the written one otherwise.
func (b partBars) Beat(i int) model.Duration {
	return beatOfMeter(b.p.TimeAt(b.first + i))
}

func beatOfMeter(t model.TimeSignature) model.Duration {
	if t.BeatValue <= 0 {
		return model.Duration{Num: 1, Den: 4}
	}
	if t.BeatValue >= 8 && t.Beats > 3 && t.Beats%3 == 0 {
		return model.Duration{Num: 3, Den: t.BeatValue}
	}
	return model.Duration{Num: 1, Den: t.BeatValue}
}

// handlePerform writes a take into a staff, and says what to play it
// against.
//
//	GET  /api/perform?part=N&measure=M   the click: the tempo there, the
//	                                     beat the bar is counted in, and
//	                                     how many to a bar
//	POST /api/perform                    a take, written
func (a *App) handlePerform(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		a.performClick(w, r)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var doc takeDoc
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&doc); err != nil {
		http.Error(w, "the take could not be read: "+err.Error(), http.StatusBadRequest)
		return
	}
	unit, err1 := parseFraction(doc.Unit)
	grid, err2 := parseFraction(doc.Grid)
	if err1 != nil || err2 != nil || doc.BPM <= 0 {
		http.Error(w, "a take says the tempo it was played at, the beat that "+
			"tempo counts, and the shortest note meant", http.StatusBadRequest)
		return
	}
	if len(doc.Notes) == 0 {
		http.Error(w, "nothing was played", http.StatusBadRequest)
		return
	}

	a.lock()
	defer a.mu.Unlock()
	if doc.Part < 0 || doc.Part >= len(a.score.Parts) {
		http.Error(w, "there is no such staff", http.StatusBadRequest)
		return
	}
	p := a.score.MusicOf(doc.Part)
	if doc.Measure < 0 || doc.Measure >= len(p.Measures) {
		http.Error(w, "there is no such bar", http.StatusBadRequest)
		return
	}
	events := perform.Quantize(doc.Notes, perform.Options{BPM: doc.BPM, Unit: unit, Grid: grid, Line: doc.Line})
	bars := perform.Lay(events, grid, partBars{p: p, first: doc.Measure})
	if len(bars) == 0 {
		http.Error(w, "nothing in the take could be written", http.StatusBadRequest)
		return
	}

	// Bars enough for all of it, on every staff, so the barlines still
	// line up.
	for len(p.Measures) < doc.Measure+len(bars) {
		for _, q := range a.score.Parts {
			if !q.Mirrors() {
				q.AppendMeasure()
			}
		}
	}
	notes := 0
	for i, pieces := range bars {
		at := doc.Measure + i
		m := p.Measures[at]
		for len(m.Voices) <= doc.Voice {
			m.Voices = append(m.Voices, &model.Voice{})
		}
		v := m.Voices[doc.Voice]
		if v == nil {
			v = &model.Voice{}
			m.Voices[doc.Voice] = v
		}
		v.Elements = nil
		for _, pc := range pieces {
			v.Elements = append(v.Elements, a.performed(p, at, pc))
			if len(pc.Keys) > 0 && !pc.TiedBack {
				notes++
			}
		}
	}
	restEmptyMeasures(a.score)
	writeJSON(w, map[string]any{
		"status": "ok", "measure": doc.Measure, "bars": len(bars), "notes": notes,
	})
}

// performed is one piece of a take as an element of the staff: the keys
// that sounded, as the player reads them — through the staff's own
// transposition and spelled in its key — or a rest.
func (a *App) performed(p *model.Part, bar int, pc perform.Piece) model.Element {
	if len(pc.Keys) == 0 {
		return &model.Rest{Dur: pc.Dur}
	}
	key := p.KeyAt(bar)
	written := func(k int) model.Pitch {
		sounding := model.PitchInKey(k, model.KeySignature{})
		return model.PitchInKey(p.Transpose.Unapply(sounding).MIDI(), key)
	}
	if len(pc.Keys) == 1 {
		n := &model.Note{Pitch: written(pc.Keys[0]), Dur: pc.Dur}
		n.TieStart, n.TieStop = pc.TiedOn, pc.TiedBack
		return n
	}
	ch := &model.Chord{Dur: pc.Dur}
	for _, k := range pc.Keys {
		ch.Notes = append(ch.Notes, &model.Note{Pitch: written(k), Dur: pc.Dur})
	}
	ch.TieStart, ch.TieStop = pc.TiedOn, pc.TiedBack
	return ch
}

// parseFraction reads "1/16".
func parseFraction(s string) (model.Duration, error) {
	var num, den int
	if _, err := fmt.Sscanf(s, "%d/%d", &num, &den); err != nil || num <= 0 || den <= 0 {
		return model.Duration{}, fmt.Errorf("%q is not a fraction of a whole note", s)
	}
	return model.Duration{Num: num, Den: den}.Reduced(), nil
}

// performClick says what a take starting at a bar is played against: the
// tempo in force there, as so many of what a minute, and the beat the bar
// is counted in, which is what is clicked — the dotted quarter in 6/8, not
// the eighth.
func (a *App) performClick(w http.ResponseWriter, r *http.Request) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	part, measure := 0, 0
	fmt.Sscan(r.URL.Query().Get("part"), &part)
	fmt.Sscan(r.URL.Query().Get("measure"), &measure)
	if part < 0 || part >= len(a.score.Parts) {
		http.Error(w, "there is no such staff", http.StatusBadRequest)
		return
	}
	p := a.score.MusicOf(part)
	if measure < 0 || measure >= len(p.Measures) {
		measure = 0
	}
	tempo := a.score.TempoAt(measure)
	unit := tempo.Unit
	if unit.Num <= 0 {
		unit = model.Duration{Num: 1, Den: 4}
	}
	bpm := tempo.BPM
	if bpm <= 0 {
		bpm = 120
	}
	t := p.TimeAt(measure)
	bar := t.BarDuration()
	if bar.IsZero() {
		bar = model.Duration{Num: 1, Den: 1}
	}
	beat := beatOfMeter(t)
	// Beats to a bar, at least one: a bar of 5/8 counted in eighths is five.
	beats := bar.Num * beat.Den / (bar.Den * beat.Num)
	if beats < 1 {
		beats = 1
	}
	writeJSON(w, map[string]any{
		"bpm": bpm, "unit": fractionOf(unit), "beat": fractionOf(beat),
		"beats": beats, "bar": fractionOf(bar),
	})
}

func fractionOf(d model.Duration) string {
	r := d.Reduced()
	return fmt.Sprintf("%d/%d", r.Num, r.Den)
}
