/*
 * figures.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package dorico

import (
	"sort"
	"strings"

	"github.com/stricaud/gscore/internal/model"
)

// The figured bass.
//
// Dorico does not keep the figures. It keeps the harmony: for each moment,
// the bass note and the notes sounding over it, by name, and beside each of
// those whether its number is printed, whether its sign is, and how. The
// figures on the page are worked out from that — which is what lets Dorico
// keep them right when the bass is transposed, and what makes reading them
// a matter of doing the same arithmetic: a note a sixth over the bass is a
// 6, printed or not as the file says.
//
// What an edition abbreviates is already decided in the file. A root
// position is a 5 and a 3 neither of which is printed; a first inversion a
// 6 that is and a 3 that is not. So none of the conventions are applied
// here, only read.
//
// The figures belong to the flow and not to a staff: they are in the
// stream the time signatures are in, and which players show them is a
// setting of each layout. Here they go under the staff of every player a
// layout shows them for, which in a score with one continuo line is that
// line.

// figuresDrawnOurWay is what is noted for a figure the project has set to
// be drawn its own way. The figure is read; the setting is not.
const figuresDrawnOurWay = "adjustments to how a figured bass is drawn"

// figures is the figured bass at one moment: a stack, and where it stands.
type figures struct {
	at   rat
	rows []model.Figure
}

// letterOf is a note name as its place among the seven.
func letterOf(name string) (int, bool) {
	if len(name) != 1 {
		return 0, false
	}
	at := strings.IndexByte("CDEFGAB", name[0])
	return at, at >= 0
}

// signNamed is one of Dorico's accidentals as the sign that is printed, and
// how many semitones it bends the note, which is what says which way a
// stroke through a figure goes.
func signNamed(kind string) (model.Accidental, int, bool) {
	switch kind {
	case "kNatural":
		return model.Natural, 0, true
	case "kSharp":
		return model.Sharp, 1, true
	case "kFlat":
		return model.Flat, -1, true
	case "kDoubleSharp":
		return model.DoubleSharp, 2, true
	case "kDoubleFlat":
		return model.DoubleFlat, -2, true
	}
	return model.NoAccidental, 0, false
}

// shown says whether a part of a figure is printed, and whether in
// brackets. Anything but a plain yes or a bracketed one is a no: the file
// says "hide" for what is left out, and "as the options say" only for the
// half of a suspension that is not there.
func shown(how string) (visible, parens bool) {
	switch how {
	case "kShow":
		return true, false
	case "kParenthesise":
		return true, true
	}
	return false, false
}

// figureOf is one printed figure: a note over the bass as the number it is,
// with its sign. Nothing where neither is printed.
func figureOf(bass int, name, sign string, number, alteration, how, where string,
	compound bool, signsAfter bool, key model.KeySignature,
	skipped map[string]int) (model.Figure, bool) {

	letter, ok := letterOf(name)
	if !ok {
		skipped["figured bass on a note gscore could not name"]++
		return model.Figure{}, false
	}
	showNumber, bracketNumber := shown(number)
	showSign, bracketSign := shown(alteration)
	if !showNumber && !showSign {
		return model.Figure{}, false
	}
	var f model.Figure
	f.Parens = bracketNumber || bracketSign
	if showNumber {
		f.Number = (letter-bass+7)%7 + 1
		if compound {
			f.Number += 7
		}
	}
	if showSign {
		acc, bend, known := signNamed(sign)
		if !known {
			skipped["figured bass signs gscore has no figure for"]++
		}
		f.Accidental = acc
		switch where {
		case "kAfterNumber":
			f.AccidentalAfter = true
		case "kBeforeNumber":
		default:
			f.AccidentalAfter = signsAfter
		}
		// A stroke through the number in place of the sign: raised where
		// the note stands above what the key makes of it, which is nearly
		// every one of them, and lowered where it stands below.
		if how == "kUseSlashOrSymbol" && showNumber {
			f.Stroke = 1
			if bend < key.AlterFor(model.Step(letter)) {
				f.Stroke = -1
			}
		}
	}
	return f, true
}

// readFigures reads the figured bass of a flow: every stack, in order.
//
// A suspension is one event in the file — the fourth, and the third it
// falls to, and how long after — and two stacks on the page: the 4 where
// the event is and the 3 where it resolves, in the same row. So it is read
// as two, the second with its other rows left empty to keep that one in
// its place.
func readFigures(t *tree, streams *streams, bars []bar, skipped map[string]int) []figures {
	// Whether a sign goes after its number where the figure does not say:
	// the project's own choice, and before unless it says otherwise.
	signsAfter := false
	for _, o := range t.every("figuredBassEngravingOptions") {
		signsAfter = t.str(o, "accidentalPositionRelativeToNumber") == "kAfter"
	}

	var out []figures
	for _, p := range streams.ofKind("kGlobalTimebaseStream") {
		for _, e := range t.children(t.child(p.node, "events")) {
			if t.nameOf(e) != "FiguredBassEventDefinition" {
				continue
			}
			at, ok := parseRat(t.str(e, "position"))
			if !ok {
				continue
			}
			at = at.add(p.at)

			// How long the figures are held, and how long after them a
			// suspension resolves.
			var hold, resolve rat
			hold.d, resolve.d = 1, 1
			for _, entry := range t.children(t.path(e, "propertyTable", "entries")) {
				value, _ := parseRat(quoted(t.str(entry, "value")))
				switch t.str(entry, "propertyType") {
				case "kFiguredBassHoldOffset":
					hold = value
				case "kFiguredBassResolutionOffset":
					resolve = value
				default:
					// Above the staff where the rest are below, one line
					// where there would be two: how it is drawn, not what
					// it says.
					skipped[figuresDrawnOurWay]++
				}
			}

			data := t.child(e, "figuredBassEventData")
			bass, ok := letterOf(t.str(t.child(data, "originalBassNoteInScore"), "noteName"))
			if !ok {
				skipped["figured bass with no bass note to count from"]++
				continue
			}
			key := keyAt(bars, at)
			pitches := t.children(t.child(data, "figuredBassPitches"))
			looks := t.children(t.child(data, "appearanceInfo"))

			// A row is what is printed first and, for a suspension, what
			// it falls to.
			type row struct {
				first, then model.Figure
				falls       bool
			}
			var rows []row
			for i, pitch := range pitches {
				var look int32 = -1
				if i < len(looks) {
					look = looks[i]
				}
				compound := t.str(look, "isCompoundInterval") == "true"
				main, hasMain := figureOf(bass, t.str(pitch, "noteName"),
					t.str(pitch, "accidentalType"),
					t.str(look, "visibilityForMainNumber"),
					t.str(look, "visibilityForMainAlteration"),
					t.str(look, "mainAlterationType"),
					t.str(look, "relativePositionOfMainAlteration"),
					compound, signsAfter, key, skipped)
				if held := t.str(pitch, "noteNameForSuspensionIfAny"); held != "" {
					sus, hasSus := figureOf(bass, held,
						t.str(pitch, "accidentalTypeForSuspensionIfAny"),
						t.str(look, "visibilityForSuspensionNumber"),
						t.str(look, "visibilityForSuspensionAlteration"),
						t.str(look, "suspensionAlterationType"),
						t.str(look, "relativePositionOfSuspensionAlteration"),
						compound, signsAfter, key, skipped)
					if hasSus {
						rows = append(rows, row{first: sus, then: main, falls: hasMain})
						continue
					}
				}
				if hasMain {
					rows = append(rows, row{first: main})
				}
			}
			// The largest on top, which is how a stack is read and not how
			// the file lists it.
			sort.SliceStable(rows, func(i, j int) bool {
				return rows[i].first.Number > rows[j].first.Number
			})

			first := figures{at: at}
			then := figures{at: at.add(resolve)}
			falls := false
			for _, r := range rows {
				f := r.first
				switch {
				case r.falls && !resolve.zero():
					// Held as far as it resolves and no further: the line,
					// if there is one, belongs to what it falls to.
					falls = true
					next := r.then
					if resolve.less(hold) {
						next.Hold = hold.sub(resolve).dur()
					}
					then.rows = append(then.rows, next)
				default:
					if !hold.zero() {
						f.Hold = hold.dur()
					}
					then.rows = append(then.rows, model.Figure{})
				}
				first.rows = append(first.rows, f)
			}
			// Held, and nothing printed: a line on its own, which says the
			// harmony before goes on under a bass that has moved.
			if len(first.rows) == 0 && !hold.zero() {
				first.rows = []model.Figure{{Hold: hold.dur()}}
			}
			if len(first.rows) > 0 {
				out = append(out, first)
			}
			if falls {
				// Rows left empty under the last one printed hold nothing
				// in place.
				for len(then.rows) > 0 && then.rows[len(then.rows)-1] == (model.Figure{}) {
					then.rows = then.rows[:len(then.rows)-1]
				}
				out = append(out, then)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].at.less(out[j].at) })
	return out
}

// figuredPlayers is which players the project shows the figures for, by
// their ids: everybody some layout names.
func figuredPlayers(t *tree) map[string]bool {
	out := map[string]bool{}
	for _, o := range t.every("figuredBassLayoutOptions") {
		for _, id := range splitIDs(t.str(o, "playersToShowFiguredBass")) {
			out[id] = true
		}
	}
	return out
}

// putFigures writes the figures under a staff's bass line: each stack on
// the note sounding where it stands, with how far into that note it is.
//
// A stack over a rest is left out, and that is not something lost. Dorico
// does not print one there either — it keeps the harmony for the moment
// and shows it only where there is a bass note to figure.
func putFigures(p *model.Part, bars []bar, all []figures) (onRests, nowhere int) {
	for _, f := range all {
		i := barAt(bars, f.at)
		if i < 0 || i >= len(p.Measures) || len(p.Measures[i].Voices) == 0 {
			nowhere++
			continue
		}
		where := bars[i].at
		var under model.Element
		var from rat
		for _, el := range p.Measures[i].Voices[0].Elements {
			if where.cmp(f.at) > 0 {
				break
			}
			if marksOf(el) != nil {
				under, from = el, where
			}
			d := el.Duration()
			where = where.add(rat{int64(d.Num) * 4, int64(d.Den)})
		}
		if under == nil {
			nowhere++
			continue
		}
		if _, rest := under.(*model.Rest); rest {
			onRests++
			continue
		}
		mk := marksOf(under)
		mk.Figures = append(mk.Figures, model.FiguredBass{
			After: f.at.sub(from).dur(), Figures: f.rows,
		})
	}
	return onRests, nowhere
}
