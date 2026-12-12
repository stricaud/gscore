/*
 * slashes.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"net/http"
	"strconv"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
)

// Slash notation: music written as rhythm with no pitch, for a player to
// fill with chords of their own.
//
// Two kinds, as charts use them. A bar of beat slashes — one stemless slash
// on every beat — says "comp here", usually under a chord symbol. Rhythmic
// slashes keep a rhythm's stems, beams, ties and dots and only lose the
// pitch: "play this rhythm, voicing is yours". Either way the slash sits on
// the middle line and is not played; see engrave's slashed and playback's
// isSlash, which go by the notehead.
//
// The rhythmic kind is the notehead endpoint with shape=slash and toggle=1,
// so the notes keep their pitches and come back from slashes as they went
// in. The beat kind is here, because it writes the bar anew.

// handleSlashFill fills a run of bars of one voice with beat slashes.
//
// What was in that voice of those bars is replaced: that is what filling a
// bar with slashes is for. Its chord symbols and words are not, being the
// whole of what a bar of slashes is there to carry — each goes on the slash
// of the beat it stood in.
func (a *App) handleSlashFill(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	partIdx, _ := strconv.Atoi(q.Get("part"))
	measIdx, _ := strconv.Atoi(q.Get("measure"))
	voice, _ := strconv.Atoi(q.Get("voice"))
	if voice < 0 {
		voice = 0
	}
	to := measIdx
	if v := q.Get("to"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > to {
			to = n
		}
	}

	a.lock()
	defer a.mu.Unlock()

	bars := 0
	for i := measIdx; i <= to; i++ {
		p, m, err := a.locate(partIdx, i)
		if err != nil {
			if i == measIdx {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			break // the run ran off the end of the staff
		}
		for len(m.Voices) <= voice {
			m.Voices = append(m.Voices, &model.Voice{})
		}
		ts := p.TimeAt(i)
		middle := engrave.PitchForStep(p.ClefAt(i), 4)
		was := m.Voices[voice].Elements
		now := slashBeats(ts.BarDuration(), ts.BeatUnit(), middle)
		carryOver(was, now)
		m.Voices[voice].Elements = now
		bars++
	}
	writeJSON(w, map[string]any{"status": "ok", "bars": bars})
}

// slashBeats is a bar of beat slashes: one on every beat of the meter, and
// one for whatever is left over in a bar that is not a whole number of
// beats. Each is a note of the beat's length on the middle line, with a
// slash for a head and no stem.
func slashBeats(bar, beat model.Duration, middle model.Pitch) []model.Element {
	var out []model.Element
	add := func(d model.Duration) {
		n := &model.Note{Pitch: middle, Dur: d, Head: model.HeadSlash}
		n.Stemless = true
		out = append(out, n)
	}
	left := bar
	for !beat.IsZero() && left.Cmp(beat) >= 0 {
		add(beat)
		left = left.Sub(beat)
	}
	if !left.IsZero() {
		add(left)
	}
	return out
}

// carryOver moves the chord symbols and words written in a bar onto the
// slashes that replace its notes: each onto the slash of the beat it stood
// in, which is where a chart's change of chord is read.
func carryOver(was, now []model.Element) {
	starts := make([]model.Duration, len(now))
	at := model.Duration{Num: 0, Den: 1}
	for i, el := range now {
		starts[i] = at
		at = at.Add(el.Duration())
	}
	on := func(t model.Duration) *model.Marks {
		k := 0
		for i := range now {
			if starts[i].Cmp(t) <= 0 {
				k = i
			}
		}
		if n, ok := now[k].(*model.Note); ok {
			return &n.Marks
		}
		return nil
	}
	at = model.Duration{Num: 0, Den: 1}
	for _, el := range was {
		if mk := marksOfElement(el); mk != nil && len(now) > 0 {
			if to := on(at); to != nil {
				if mk.Chord != nil && to.Chord == nil {
					to.Chord = mk.Chord
				}
				to.Texts = append(to.Texts, mk.Texts...)
			}
		}
		at = at.Add(el.Duration())
	}
}
