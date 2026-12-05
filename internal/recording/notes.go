/*
 * notes.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package recording

import (
	"math"
	"sort"
)

// A passage played into the microphone, as notes.
//
// Read's question is "which note is this recording"; this one is "which
// notes, and when", of a recording of somebody playing in time. One line of
// melody — a voice, a whistle, a flute — and not chords, which are another
// problem altogether.
//
// Two readings of the same sound, put together. How loud it is, every few
// milliseconds, says when something started: a note begins with a rise,
// whether it is sung, blown, bowed or plucked. The pitch, every hundredth
// of a second, says what was playing and when that changed. A note is a
// stretch of one pitch; it starts at the rise nearest its first moment, and
// a rise in the middle of a stretch is the same note played again.
//
// The same rises, read on their own, are what a clap is: see Onsets, which
// is how the delay between the click and the microphone is measured. Both
// are timed the same way, so whatever lag there is in the timing is the
// same lag in both, and measuring it on claps takes it off notes.

// Heard is one note of a passage: which key, and from when to when, in
// seconds from the start of the recording.
type Heard struct {
	Key int     `json:"key"`
	On  float64 `json:"on"`
	Off float64 `json:"off"`
}

// listenRate is what a recording is brought down to before it is read: high
// enough for the top of a whistle, which is about four thousand hertz, and
// low enough that reading the pitch a hundred times a second is quick.
const listenRate = 16000

// decimated is a recording brought down to about listenRate, by averaging
// runs of samples, and the rate it is at afterwards.
func decimated(data []int16, rate int) ([]float64, int) {
	f := rate / listenRate
	if f < 1 {
		f = 1
	}
	out := make([]float64, len(data)/f)
	for i := range out {
		var sum float64
		for j := 0; j < f; j++ {
			sum += float64(data[i*f+j])
		}
		out[i] = sum / float64(f) / 32768
	}
	return out, rate / f
}

// envelope is how loud a recording is every five milliseconds, over ten,
// and how far apart its readings are in seconds.
func envelope(x []float64, rate int) ([]float64, float64) {
	hop := rate / 200
	win := rate / 100
	if hop < 1 || win < 1 {
		return nil, 0
	}
	var out []float64
	for s := 0; s+win <= len(x); s += hop {
		var sum float64
		for _, v := range x[s : s+win] {
			sum += v * v
		}
		out = append(out, math.Sqrt(sum/float64(win)))
	}
	return out, float64(hop) / float64(rate)
}

// gateOf is the level under which a recording is the room: four times its
// quietest fifth, and never under about -48 dB.
func gateOf(env []float64) float64 {
	if len(env) == 0 {
		return 1
	}
	sorted := append([]float64(nil), env...)
	sort.Float64s(sorted)
	floor := sorted[len(sorted)/5]
	return math.Max(floor*4, 0.004)
}

// rises are the moments something starts, as indexes into an envelope: the
// level above the gate and well above where it was a moment before, and
// not within fifty milliseconds of the last one.
func rises(env []float64, step float64) []int {
	gate := gateOf(env)
	apart := int(0.05 / step)
	var out []int
	for j := 4; j < len(env); j++ {
		if env[j] < gate {
			continue
		}
		low := env[j-1]
		for k := j - 4; k < j; k++ {
			if env[k] < low {
				low = env[k]
			}
		}
		if env[j] < low*1.8 || env[j]-low < gate {
			continue
		}
		if len(out) > 0 && j-out[len(out)-1] < apart {
			continue
		}
		// From where the rise began, not where it was noticed: back down
		// to the last reading at the bottom of it.
		at := j
		for at > 0 && env[at-1] < env[at] && env[at-1] > low*1.05 {
			at--
		}
		out = append(out, at)
	}
	return out
}

// riseTime is when a rise found at an envelope reading happened: the middle
// of that reading's window, since the start of the sound is somewhere in it.
func riseTime(j int, step float64) float64 {
	return float64(j)*step + step
}

// Onsets are the moments something starts in a recording — a clap, a
// struck note — in seconds from its start.
func Onsets(data []int16, rate int) []float64 {
	if rate <= 0 || len(data) == 0 {
		return nil
	}
	x, r := decimated(data, rate)
	env, step := envelope(x, r)
	var out []float64
	for _, j := range rises(env, step) {
		out = append(out, riseTime(j, step))
	}
	return out
}

// Notes are the notes of one line of melody in a recording, in order.
func Notes(data []int16, rate int) []Heard {
	if rate <= 0 || len(data) == 0 {
		return nil
	}
	x, r := decimated(data, rate)
	env, step := envelope(x, r)
	if len(env) == 0 {
		return nil
	}
	gate := gateOf(env)
	starts := rises(env, step)

	// The pitch a hundred times a second, where it is loud enough to have
	// one: a key, or -1.
	maxTau := int(float64(r) / Lowest)
	win := maxTau * 2
	hop := r / 100
	if hop < 1 || len(x) < win {
		return nil
	}
	pitchStep := float64(hop) / float64(r)
	var exact []float64 // the pitch as a fractional key, or NaN
	var times []float64
	for s := 0; s+win <= len(x); s += hop {
		p := math.NaN()
		// Loud enough, read where the window is.
		at := int((float64(s) + float64(win)/2) / float64(r) / step)
		if at >= 0 && at < len(env) && env[at] >= gate {
			frame := make([]int16, win)
			for i, v := range x[s : s+win] {
				frame[i] = int16(math.Max(-32768, math.Min(32767, v*32768)))
			}
			if hz, ok := yin(frame, r, maxTau); ok && hz >= 20 && hz <= 5000 {
				p = 69 + 12*math.Log2(hz/440)
			}
		}
		exact = append(exact, p)
		times = append(times, (float64(s)+float64(win)/2)/float64(r))
	}

	// Which key each reading belongs to, held through a wobble.
	//
	// A voice is seldom dead on a key: it sings a note a little flat, with
	// vibrato across it, and a note pitched near the line between two keys
	// crosses that line several times a second. Read reading by reading,
	// one held note came out as a run of alternating short ones. So a note
	// keeps its key while the pitch stays within three quarters of a
	// semitone of it, and a new key is taken only when the pitch has gone
	// past that and stayed there for three readings.
	keys := make([]int, len(exact))
	cur := -1
	for i, p := range exact {
		switch {
		case math.IsNaN(p):
			keys[i], cur = -1, -1
		case cur >= 0 && math.Abs(p-float64(cur)) <= 0.75:
			keys[i] = cur
		default:
			cand := int(math.Round(p))
			steady := true
			for k := i + 1; k <= i+2 && k < len(exact); k++ {
				if math.IsNaN(exact[k]) || math.Abs(exact[k]-float64(cand)) > 0.75 {
					steady = false
				}
			}
			if steady || cur < 0 {
				cur = cand
			}
			keys[i] = cur
		}
	}
	// A single reading unlike both its neighbours is a wobble, not a note.
	for i := 1; i+1 < len(keys); i++ {
		if keys[i-1] == keys[i+1] && keys[i] != keys[i-1] {
			keys[i] = keys[i-1]
		}
	}

	// The rise nearest a moment, if one is near enough: from sixty
	// milliseconds before to twenty after.
	riseNear := func(t float64) (float64, bool) {
		best, found := 0.0, false
		for _, j := range starts {
			rt := riseTime(j, step)
			if rt < t-0.06 || rt > t+0.02 {
				continue
			}
			if !found || math.Abs(rt-t) < math.Abs(best-t) {
				best, found = rt, true
			}
		}
		return best, found
	}

	// Stretches of one key.
	type run struct {
		key, from, to int // readings, inclusive
		rose          bool
	}
	var runs []run
	for i := 0; i < len(keys); {
		if keys[i] < 0 {
			i++
			continue
		}
		j := i
		for j+1 < len(keys) && keys[j+1] == keys[i] {
			j++
		}
		_, rose := riseNear(times[i])
		runs = append(runs, run{key: keys[i], from: i, to: j, rose: rose})
		i = j + 1
	}

	// A short stretch is not a note of its own unless something started it,
	// and something else started the note after it.
	//
	// A voice does not land on a note: it slides into it from below, falls
	// away from it at the end, and passes through a key or two on the way
	// from one note to the next. Each of those is a stretch of a key, a
	// few hundredths of a second long, and read as notes they were notes —
	// three or four of them crowded onto the same beat, which the rhythm
	// then wrote as a chord. So a stretch shorter than this, with no rise
	// at its start, goes to the stretch it runs straight into: the note
	// after it where it leads into one, the note before it where it trails
	// off one, and nowhere where it touches neither.
	short := int(math.Ceil(0.09 / pitchStep))
	touching := func(a, b run) bool { return b.from-a.to <= 2 }
	for changed := true; changed; {
		changed = false
		for k := 0; k < len(runs); k++ {
			r := runs[k]
			if r.to-r.from+1 >= short {
				continue
			}
			// Started by a rise and running straight on into a note that
			// was not: the voice began low and slid up, and the note it
			// began is the one it arrived at.
			intoNext := k+1 < len(runs) && touching(r, runs[k+1]) && !runs[k+1].rose
			if r.rose && !intoNext {
				continue
			}
			switch {
			case k+1 < len(runs) && touching(r, runs[k+1]):
				runs[k+1].from = r.from
				runs[k+1].rose = runs[k+1].rose || r.rose
			case k > 0 && touching(runs[k-1], r):
				runs[k-1].to = r.to
			}
			runs = append(runs[:k], runs[k+1:]...)
			changed = true
			break
		}
	}

	// And at least forty milliseconds, whatever started it.
	minRun := int(math.Ceil(0.04 / pitchStep))
	var out []Heard
	for _, r := range runs {
		if r.to-r.from+1 < minRun {
			continue
		}
		on := times[r.from] - pitchStep/2
		if rt, ok := riseNear(times[r.from]); ok {
			on = rt
		}
		off := times[r.to] + pitchStep/2
		// The same note played again without a break: a rise inside the
		// stretch, well after its start, splits it there.
		cut := on
		for _, st := range starts {
			rt := riseTime(st, step)
			if rt > cut+0.08 && rt < off-0.04 {
				out = append(out, Heard{Key: r.key, On: cut, Off: rt})
				cut = rt
			}
		}
		out = append(out, Heard{Key: r.key, On: cut, Off: off})
	}
	// Two stretches of the same key with only a moment between them, and
	// no rise to start the second: one note, which the wobble broke.
	var merged []Heard
	for _, h := range out {
		if n := len(merged); n > 0 {
			last := &merged[n-1]
			if last.Key == h.Key && h.On-last.Off < 0.03 {
				if _, rose := riseNear(h.On + 0.02); !rose {
					last.Off = h.Off
					continue
				}
			}
		}
		merged = append(merged, h)
	}
	return merged
}
