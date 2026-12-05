/*
 * perform.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

// Package perform turns music played in time into music written down.
//
// Somebody plays along with a click: each key goes down and comes up at a
// moment, and none of the moments is on the beat, because nobody plays on
// the beat — they play near it. What comes out has to be notation: notes of
// lengths that can be written, starting where the beats are, tied over
// barlines and spelled so that the beats can be seen.
//
// Two steps, kept apart because they are two questions. Quantize says what
// was meant: when each note started and how long it was, on a grid as fine
// as the player asked for, and where the silences are long enough to be
// rests. Lay writes that into bars.
//
// Nothing here knows where the timings came from. A MIDI keyboard gives
// them exactly; a microphone gives them as well as the sound can be read.
// The same notes come out of both.
package perform

import (
	"math"
	"sort"

	"github.com/stricaud/gscore/internal/model"
)

// Played is one key held down: which key, and when it went down and came
// up, in seconds from the first beat of the take. A key still down when the
// take ended comes up at the end.
type Played struct {
	Key int     `json:"key"`
	On  float64 `json:"on"`
	Off float64 `json:"off"`
}

// Options are what the take was played against.
type Options struct {
	// BPM and Unit are the tempo of the click: BPM beats a minute, each
	// beat a Unit long — a quarter, or a dotted quarter in 6/8.
	BPM  float64
	Unit model.Duration
	// Grid is the finest step a note may start on or last for: the shortest
	// note somebody means to play. A sixteenth, typically.
	Grid model.Duration
	// Line says the take is one line of melody — a voice, a whistle, a
	// flute — and never a chord. Two notes that land on the same step are
	// then one note too many and not a chord: the one held longer is the
	// one that was meant, and the other a slide into it.
	Line bool
}

// Event is a stretch of the take as it is meant: a chord, a note, or a rest
// where Keys is empty. At and Dur are in steps of the grid.
type Event struct {
	At, Dur int
	Keys    []int
}

// Quantize says what was meant by what was played.
//
// Each note starts at the step of the grid nearest where its key went down,
// and keys that land on the same step are one chord. A note lasts until the
// next one starts — players lift a finger early before the next note, and a
// gap that small is the lifting and not a rest, and nor is the gap after a
// note played short: a staccato quarter is still a quarter. It is a rest
// where the silence is a whole beat or more — a quarter and then a beat of
// nothing is a quarter and a rest. The last note lasts as long as it was
// held.
//
// Silence before the first note is a rest from the first beat.
func Quantize(notes []Played, o Options) []Event {
	if len(notes) == 0 || o.BPM <= 0 || o.Unit.Num <= 0 || o.Grid.Num <= 0 {
		return nil
	}
	// Seconds to steps of the grid: seconds × beats a second × whole notes
	// a beat ÷ whole notes a step.
	perStep := o.Grid.Float()
	perSecond := o.BPM / 60 * o.Unit.Float()
	step := func(seconds float64) int {
		return int(math.Round(math.Max(0, seconds) * perSecond / perStep))
	}

	type chord struct {
		at, end int
		keys    map[int]bool
		// held is how long the longest key of it was held, for a line,
		// where only that one is kept.
		held float64
		key  int
	}
	byStep := map[int]*chord{}
	for _, n := range notes {
		if n.Key < 0 || n.Key > 127 {
			continue
		}
		at := step(n.On)
		end := step(n.Off)
		if end <= at {
			end = at + 1
		}
		c := byStep[at]
		if c == nil {
			c = &chord{at: at, end: end, keys: map[int]bool{}, held: -1}
			byStep[at] = c
		}
		if o.Line {
			if held := n.Off - n.On; held > c.held {
				c.held, c.key = held, n.Key
				c.keys = map[int]bool{n.Key: true}
			}
		} else {
			c.keys[n.Key] = true
		}
		if end > c.end {
			c.end = end
		}
	}
	var chords []*chord
	for _, c := range byStep {
		chords = append(chords, c)
	}
	sort.Slice(chords, func(i, j int) bool { return chords[i].at < chords[j].at })

	// The shortest silence written as a rest, in steps: a beat, and never
	// less than one step.
	restMin := int(math.Round(o.Unit.Float() / perStep))
	if restMin < 1 {
		restMin = 1
	}

	var out []Event
	if len(chords) > 0 && chords[0].at > 0 {
		out = append(out, Event{At: 0, Dur: chords[0].at})
	}
	for i, c := range chords {
		var keys []int
		for k := range c.keys {
			keys = append(keys, k)
		}
		sort.Ints(keys)
		end := c.end
		if i+1 < len(chords) {
			next := chords[i+1].at
			if end > next || next-end < restMin {
				end = next
			}
		}
		out = append(out, Event{At: c.at, Dur: end - c.at, Keys: keys})
		if i+1 < len(chords) && end < chords[i+1].at {
			out = append(out, Event{At: end, Dur: chords[i+1].at - end})
		}
	}
	return out
}

// Bars is what Lay needs to know about the bars it writes into, from the
// first of them: how long each is, and what beat it is counted in.
type Bars interface {
	Length(i int) model.Duration
	Beat(i int) model.Duration
}

// Piece is one element as Lay writes it: a note, a chord or a rest of a
// length that can be written, with whether it is tied to the one before and
// to the one after.
type Piece struct {
	Dur              model.Duration
	Keys             []int
	TiedBack, TiedOn bool
}

// Lay writes a take into bars, from the start of the first: each bar its
// pieces. Notes that cross a barline are tied over it, and every length is
// spelled into lengths that can be written, along the beats rather than
// across them. The last bar is filled out with rests.
func Lay(events []Event, grid model.Duration, bars Bars) [][]Piece {
	if len(events) == 0 || grid.Num <= 0 {
		return nil
	}
	var out [][]Piece
	bar, barAt := 0, model.Duration{Num: 0, Den: 1} // where the bar began
	length := bars.Length(0)
	var current []Piece
	// put lays a stretch starting at at (in whole notes from the take's
	// start) of length d, crossing as many barlines as it has to.
	put := func(at, d model.Duration, keys []int) {
		first := true
		for d.Num > 0 {
			in := at.Sub(barAt).Reduced()
			left := length.Sub(in).Reduced()
			take := d
			if take.Cmp(left) > 0 {
				take = left
			}
			pieces := spellAt(take, in, bars.Beat(bar))
			for i, p := range pieces {
				pc := Piece{Dur: p, Keys: keys}
				if len(keys) > 0 {
					pc.TiedBack = !first || i > 0
					pc.TiedOn = i < len(pieces)-1 || take.Cmp(d) < 0
				}
				current = append(current, pc)
			}
			first = false
			at = at.Add(take).Reduced()
			d = d.Sub(take).Reduced()
			if at.Sub(barAt).Reduced().Cmp(length) >= 0 {
				out = append(out, current)
				current = nil
				barAt = barAt.Add(length).Reduced()
				bar++
				length = bars.Length(bar)
			}
		}
	}
	for _, e := range events {
		put(grid.Scale(e.At, 1).Reduced(), grid.Scale(e.Dur, 1).Reduced(), e.Keys)
	}
	if len(current) > 0 {
		in := sumOf(current)
		if left := length.Sub(in).Reduced(); left.Num > 0 {
			for _, p := range spellAt(left, in, bars.Beat(bar)) {
				current = append(current, Piece{Dur: p})
			}
		}
		out = append(out, current)
	}
	return out
}

func sumOf(pieces []Piece) model.Duration {
	total := model.Duration{Num: 0, Den: 1}
	for _, p := range pieces {
		total = total.Add(p.Dur).Reduced()
	}
	return total
}

// writable are the lengths one notehead can be, longest first: a whole note
// down to a sixty-fourth, each plain and dotted.
var writable = func() []model.Duration {
	var out []model.Duration
	for den := 1; den <= 64; den *= 2 {
		out = append(out, model.Duration{Num: 3, Den: den * 2}.Reduced(), model.Duration{Num: 1, Den: den})
	}
	return out
}()

// spellAt breaks a length starting at a point of the bar into lengths that
// can be written, so that the beats can be seen: one that starts between
// beats is written up to the next beat first, and from a beat the longest
// that fits is taken. A quarter that starts on the second eighth of a bar of
// 4/4 is an eighth tied to an eighth, which is how it is read; three beats
// from the second beat are a dotted half.
func spellAt(d, at, beat model.Duration) []model.Duration {
	var out []model.Duration
	for d.Num > 0 {
		limit := d
		if beat.Num > 0 {
			if off := remainder(at, beat); off.Num > 0 {
				if to := beat.Sub(off).Reduced(); to.Cmp(limit) < 0 {
					limit = to
				}
			}
		}
		piece := model.Duration{}
		for _, w := range writable {
			if w.Cmp(limit) <= 0 {
				piece = w
				break
			}
		}
		if piece.Num == 0 {
			// Shorter than anything that can be written: what the grid
			// cannot make, and so nothing a player meant.
			break
		}
		out = append(out, piece)
		at = at.Add(piece).Reduced()
		d = d.Sub(piece).Reduced()
	}
	return out
}

// remainder is how far into a beat a point of the bar falls.
func remainder(at, beat model.Duration) model.Duration {
	a, b := at.Reduced(), beat.Reduced()
	if a.Num <= 0 || b.Num <= 0 {
		return model.Duration{Num: 0, Den: 1}
	}
	// a/b in whole beats, in integers: a.Num*b.Den / (a.Den*b.Num).
	num := int64(a.Num) * int64(b.Den)
	den := int64(a.Den) * int64(b.Num)
	whole := num / den
	return a.Sub(b.Scale(int(whole), 1)).Reduced()
}
