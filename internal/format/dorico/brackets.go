/*
 * brackets.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package dorico

import (
	"regexp"
	"sort"
	"strconv"

	"github.com/stricaud/gscore/internal/model"
)

// The brackets down the left of a score.
//
// Dorico brackets an orchestra by itself, family by family, and writes
// nothing about it. What it writes is the exception: a score whose
// bracketing somebody has set by hand carries an event saying so, in the
// stream the time signatures are in, listing every bracket, sub-bracket and
// brace from the staff it starts on to the staff it ends on.
//
// That event stands at the beginning of the flow in every score that has
// one, because that is where a score's bracketing is decided. It was read
// as a change of bracketing in the middle of the music, which gscore cannot
// make, and so the one thing it nearly always is — the bracketing of the
// whole score — was reported as something lost. Here the one at the
// beginning is read for what it is. One further on is still a change
// partway through, and is noted: gscore brackets a score one way
// throughout, and nothing of the music is missing for it.

// bracketsMidFlow is what is noted for a change of bracketing after the
// beginning of a flow.
const bracketsMidFlow = "changes of bracketing in the middle of a flow"

// staveRef is one end of a bracket: the instrument it reaches to, or the
// two instruments that share the staff it reaches to where the score is
// condensed, and which of the instrument's staves.
type staveRef struct {
	instruments []string
	stave       int
}

// bracketing is a score's brackets as the file lists them, each a pair of
// ends.
type bracketing struct {
	brackets, subs, braces [][2]staveRef
}

var (
	variantGroup = regexp.MustCompile(`\{list: ((?:\{[a-z]+: [^{}]*\}(?:, )?)*)\}`)
	variantItem  = regexp.MustCompile(`\{([a-z]+): ([^{}]*)\}`)
)

// bracketEnds reads one of the event's lists: every bracket in it, as its
// two ends.
//
// Each is a run of numbers and then some flags. An end is written as a 1
// and an instrument, or as a 2 and two instruments for a staff two players
// share; after the instrument comes which of its staves, and a number that
// has been nought in every file looked at. The flags repeat what the 1 and
// the 2 already say and are not read.
func bracketEnds(value string) [][2]staveRef {
	var out [][2]staveRef
	for _, group := range variantGroup.FindAllStringSubmatch(value, -1) {
		var ints []int
		for _, item := range variantItem.FindAllStringSubmatch(group[1], -1) {
			if item[1] != "int" {
				continue
			}
			n, err := strconv.Atoi(item[2])
			if err != nil {
				ints = nil
				break
			}
			ints = append(ints, n)
		}
		from, rest, ok := bracketEnd(ints)
		if !ok {
			continue
		}
		to, _, ok := bracketEnd(rest)
		if !ok {
			continue
		}
		out = append(out, [2]staveRef{from, to})
	}
	return out
}

// bracketEnd reads one end off the front of the numbers, and hands back the
// rest.
func bracketEnd(ints []int) (staveRef, []int, bool) {
	if len(ints) == 0 {
		return staveRef{}, nil, false
	}
	switch ints[0] {
	case 1:
		if len(ints) < 4 {
			return staveRef{}, nil, false
		}
		return staveRef{instruments: []string{strconv.Itoa(ints[1])}, stave: ints[2]}, ints[4:], true
	case 2:
		if len(ints) < 7 {
			return staveRef{}, nil, false
		}
		return staveRef{
			instruments: []string{strconv.Itoa(ints[1]), strconv.Itoa(ints[4])},
			stave:       ints[2],
		}, ints[7:], true
	}
	return staveRef{}, nil, false
}

// fullScoreLayout is the id of the layout that is the score, where the
// project says which that is.
func fullScoreLayout(t *tree) (string, bool) {
	for _, l := range t.list(0, "layouts") {
		if t.str(l, "layoutType") == "kFullScoreLayout" {
			return t.str(l, "layoutID"), true
		}
	}
	return "", false
}

// readBracketing reads the bracketing a flow was given by hand, where it
// was: the event at the beginning of the flow, for the full score.
//
// One for another layout is a part's own and says nothing about the score.
// One after the beginning is a change partway through, which is noted.
func readBracketing(t *tree, streams *streams, skipped map[string]int) *bracketing {
	score, known := fullScoreLayout(t)
	var out *bracketing
	for _, p := range streams.ofKind("kGlobalTimebaseStream") {
		for _, e := range t.children(t.child(p.node, "events")) {
			if t.nameOf(e) != "BracketAndBarlineChangeEventDefinition" {
				continue
			}
			if known {
				layout := variantInts(t.str(e, "layoutIDWithFrameChainID"))
				if len(layout) > 0 && strconv.Itoa(layout[0]) != score {
					continue
				}
			}
			at, _ := parseRat(t.str(e, "position"))
			if !at.add(p.at).zero() {
				skipped[bracketsMidFlow]++
				continue
			}
			if out != nil {
				continue // the first one said it
			}
			got := &bracketing{}
			for _, entry := range t.children(t.path(e, "propertyTable", "entries")) {
				value := t.str(entry, "value")
				switch t.str(entry, "propertyType") {
				case "kBrackets":
					got.brackets = bracketEnds(value)
				case "kSubBrackets", "kSubSubBrackets":
					got.subs = append(got.subs, bracketEnds(value)...)
				case "kBraces":
					got.braces = bracketEnds(value)
				}
			}
			out = got
		}
	}
	return out
}

// putBrackets draws a score's brackets down its staves: a bracket round each
// family, with the barlines run through it, a line beside the staves a
// sub-bracket joins — two flutes, the violins — and a brace where the file
// asks for one.
//
// Each end names an instrument, and a bracket runs from the first staff of
// the one it starts on to the last staff of the one it ends on. One that
// would join a staff to itself is left out: the two flutes of a sub-bracket
// are one staff in a condensed score and two here, and where they are one
// there is nothing to join.
func putBrackets(s *model.Score, staves []*stave, b *bracketing) {
	if b == nil {
		return
	}
	at := map[string][]int{}
	for i, st := range staves {
		if i < len(s.Parts) {
			at[st.instrument] = append(at[st.instrument], i)
		}
	}
	span := func(ends [2]staveRef) (first, last int, ok bool) {
		first, last = -1, -1
		for _, id := range ends[0].instruments {
			for _, i := range at[id] {
				if first < 0 || i < first {
					first = i
				}
			}
		}
		for _, id := range ends[1].instruments {
			for _, i := range at[id] {
				if i > last {
					last = i
				}
			}
		}
		if first < 0 || last < 0 {
			return 0, 0, false
		}
		if last < first {
			first, last = last, first
		}
		return first, last, last > first
	}
	add := func(list [][2]staveRef, symbol model.GroupSymbol, barlines bool) {
		var made []model.StaffGroup
		for _, ends := range list {
			first, last, ok := span(ends)
			if !ok {
				continue
			}
			made = append(made, model.StaffGroup{
				First: first, Last: last, Symbol: symbol, Barlines: barlines,
			})
		}
		sort.SliceStable(made, func(i, j int) bool { return made[i].First < made[j].First })
		s.Groups = append(s.Groups, made...)
	}
	add(b.brackets, model.GroupBracket, true)
	add(b.subs, model.GroupLine, false)
	add(b.braces, model.GroupBrace, true)
}

// scoreOrder is where each player comes in the score, by its id: the order
// of the staves down the page.
//
// That is the project's player groups, where it has them. The outermost of
// them — the one with no group of its own, numbered -1 — lists every player
// in the order Setup shows and the score draws, and the project's list of
// players is only the order they were added in, moved about a little. The
// Nachtlied's choir came after the double basses in that list, its altos
// and tenors split from the sopranos by the whole string section, while
// the group and Dorico's own page have the four voices together over the
// strings. Players the group does not name keep the project's list's order,
// after the ones it does.
func scoreOrder(t *tree) map[string]int {
	out := map[string]int{}
	for _, g := range t.every("scorePlayerGroup") {
		if t.str(g, "groupID") != "-1" {
			continue
		}
		for _, id := range splitIDs(t.str(g, "playerIDs")) {
			if _, seen := out[id]; !seen {
				out[id] = len(out)
			}
		}
		break
	}
	listed := len(out)
	for i, p := range t.list(0, "scorePlayers") {
		if id := t.str(p, "playerID"); id != "" {
			if _, seen := out[id]; !seen {
				out[id] = listed + i
			}
		}
	}
	return out
}

// inScoreOrder puts a flow's staves in the order the score has its players.
//
// A flow lists its players in the order they were given to it, which is the
// order they were made in: a second horn added after the strings is last in
// that list and second in the brass on the page. Read in the flow's order
// it was drawn under the double basses.
//
// The staves of one player stay as they were, and a player the project's
// list does not have stays where the flow put it, after the ones it does.
func inScoreOrder(t *tree, staves []*stave) {
	rank := scoreOrder(t)
	if len(rank) == 0 {
		return
	}
	sort.SliceStable(staves, func(i, j int) bool {
		ri, oki := rank[staves[i].playerID]
		rj, okj := rank[staves[j].playerID]
		if oki != okj {
			return oki
		}
		return oki && ri < rj
	})
	for i, st := range staves {
		st.order = i
	}
}
