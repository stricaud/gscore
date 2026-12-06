/*
 * brackets_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * The brackets a score was given by hand, and the order of its staves.
 *
 * A project whose bracketing somebody set carries it as an event at the
 * beginning of the flow, listing each bracket by the instruments it runs
 * between. It is the score's bracketing and is read as that. And the staves
 * come in the order the score has its players, not the order they were
 * added to the flow in: a second horn added last belongs with the first.
 */

package dorico

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// The lists as a project writes them: an end is a 1 and an instrument, or a
// 2 and two instruments that share a staff; then which staff, and a nought.
const (
	someBrackets = `list: {list: {int: 2}, {int: 1}, {int: 0}, {int: 0}, {int: 32}, {int: 0}, {int: 0}, ` +
		`{int: 2}, {int: 6}, {int: 0}, {int: 0}, {int: 35}, {int: 0}, {int: 0}, {bool: false}, {bool: false}, {bool: true}, {bool: true}}, ` +
		`{list: {int: 2}, {int: 52}, {int: 0}, {int: 0}, {int: 53}, {int: 0}, {int: 0}, ` +
		`{int: 1}, {int: 48}, {int: 0}, {int: 0}, {bool: false}, {bool: false}, {bool: true}, {bool: false}}, ` +
		`{list: {int: 1}, {int: 27}, {int: 0}, {int: 0}, {int: 1}, {int: 31}, {int: 0}, {int: 0}, ` +
		`{bool: false}, {bool: false}, {bool: false}, {bool: false}}`
	someSubBrackets = `list: {list: {int: 2}, {int: 1}, {int: 0}, {int: 0}, {int: 32}, {int: 0}, {int: 0}, ` +
		`{int: 2}, {int: 1}, {int: 0}, {int: 0}, {int: 32}, {int: 0}, {int: 0}, {bool: false}, {bool: false}, {bool: true}, {bool: true}}, ` +
		`{list: {int: 1}, {int: 27}, {int: 0}, {int: 0}, {int: 1}, {int: 28}, {int: 0}, {int: 0}, ` +
		`{bool: false}, {bool: false}, {bool: false}, {bool: false}}`
)

func endsOf(list [][2]staveRef) string {
	var out []string
	for _, e := range list {
		out = append(out, strings.Join(e[0].instruments, "&")+" to "+strings.Join(e[1].instruments, "&"))
	}
	return strings.Join(out, " | ")
}

func TestABracketIsReadAsTheInstrumentsItRunsBetween(t *testing.T) {
	if got := endsOf(bracketEnds(someBrackets)); got != "1&32 to 6&35 | 52&53 to 48 | 27 to 31" {
		t.Errorf("the brackets are %s", got)
	}
	if got := endsOf(bracketEnds(someSubBrackets)); got != "1&32 to 1&32 | 27 to 28" {
		t.Errorf("the sub-brackets are %s", got)
	}
	// An empty list, and one that is not what it should be, are no brackets
	// and not a mistake to stop at.
	for _, v := range []string{"list: ", "", "list: {list: {int: 1}, {int: 4}}", "list: {list: {int: 9}, {int: 1}, {int: 0}, {int: 0}}"} {
		if got := bracketEnds(v); len(got) != 0 {
			t.Errorf("%q was read as %d brackets", v, len(got))
		}
	}
}

// orchestra is a score of these instruments, one staff each, in this order.
func orchestra(ids ...string) (*model.Score, []*stave) {
	s := model.NewScore()
	s.Parts = nil
	var staves []*stave
	for i, id := range ids {
		s.Parts = append(s.Parts, &model.Part{Name: id})
		staves = append(staves, &stave{instrument: id, playerID: fmt.Sprint(i)})
	}
	return s, staves
}

func TestTheBracketsGoRoundTheStavesTheyName(t *testing.T) {
	// Two flutes, two bassoons, two horns, a bass trombone, timpani and
	// the strings: as the lists above name them.
	s, staves := orchestra("32", "1", "6", "35", "52", "53", "48", "16", "27", "28", "29", "30", "31")
	putBrackets(s, staves, &bracketing{
		brackets: bracketEnds(someBrackets),
		subs:     bracketEnds(someSubBrackets),
	})
	var got []string
	for _, g := range s.Groups {
		got = append(got, fmt.Sprintf("%s %d-%d barlines=%v", g.Symbol, g.First, g.Last, g.Barlines))
	}
	want := []string{
		// The woodwind, the brass and the strings, each bracketed with its
		// barlines run through; the timpani between them in no bracket.
		"bracket 0-3 barlines=true", "bracket 4-6 barlines=true", "bracket 8-12 barlines=true",
		// And the two flutes, and the two violins, joined inside theirs.
		"line 0-1 barlines=false", "line 8-9 barlines=false",
	}
	if strings.Join(got, "; ") != strings.Join(want, "; ") {
		t.Errorf("the groups are\n  %s\nwant\n  %s", strings.Join(got, "; "), strings.Join(want, "; "))
	}

	// A bracket naming an instrument that is not playing in this movement
	// is left out, and so is one that would join a staff to itself.
	s, staves = orchestra("1", "27", "28")
	putBrackets(s, staves, &bracketing{
		brackets: bracketEnds(someBrackets),
		subs:     bracketEnds(someSubBrackets),
	})
	got = nil
	for _, g := range s.Groups {
		got = append(got, fmt.Sprintf("%s %d-%d", g.Symbol, g.First, g.Last))
	}
	if strings.Join(got, "; ") != "line 1-2" {
		t.Errorf("with three staves the groups are %s", strings.Join(got, "; "))
	}
	// No bracketing said: nothing is drawn, and nothing is wrong.
	s, staves = orchestra("1", "27")
	putBrackets(s, staves, nil)
	if len(s.Groups) != 0 {
		t.Errorf("with nothing said there are %d groups", len(s.Groups))
	}
}

// projectOf builds the little of a project the bracketing is read from: its
// layouts, its players in order, and one flow with one event in its global
// stream.
func projectOf(t *testing.T, at, layout string, players ...string) (*tree, *streams) {
	t.Helper()
	e := newEnc()
	var list []int32
	for _, id := range players {
		list = append(list, e.node("scorePlayer", e.leaf("playerID", id)))
	}
	event := e.node("BracketAndBarlineChangeEventDefinition",
		e.leaf("position", at),
		e.node("propertyTable", e.node("entries",
			e.node("entry", e.leaf("propertyType", "kBracketCustomOrAuto"), e.leaf("value", `string: "kCustom"`)),
			e.node("entry", e.leaf("propertyType", "kBrackets"), e.leaf("value", someBrackets)),
			e.node("entry", e.leaf("propertyType", "kSubBrackets"), e.leaf("value", someSubBrackets)),
			e.node("entry", e.leaf("propertyType", "kBraces"), e.leaf("value", "list: ")))),
		e.leaf("layoutIDWithFrameChainID", "steamVariantList:list: {int: "+layout+"}, {int: 0}, {bool: false}"))
	flow := e.node("flow",
		e.leaf("flowID", "0"),
		e.list("blocks", e.node("block",
			e.leaf("blockID", "20"),
			e.leaf("parentEventStreamType", "kGlobalTimebaseStream"),
			e.node("events", event))),
		e.list("blockInstances", e.node("blockInstance",
			e.leaf("blockInstanceID", "200"), e.leaf("blockID", "20"), e.leaf("position", "0"))),
		e.list("eventStreams", e.node("eventStream",
			e.leaf("streamID", "0"), e.leaf("blockInstanceIDs", "200"),
			e.leaf("eventStreamType", "kGlobalTimebaseStream"))))
	root := e.node("kScore",
		e.list("scorePlayers", list...),
		e.list("flows", flow),
		e.list("layouts",
			e.node("layout", e.leaf("layoutID", "7"), e.leaf("layoutType", "kPartLayout")),
			e.node("layout", e.leaf("layoutID", "0"), e.leaf("layoutType", "kFullScoreLayout"))))
	tr, err := decodeDTN(e.bytes(root))
	if err != nil {
		t.Fatal(err)
	}
	return tr, flowStreams(tr, tr.list(0, "flows")[0])
}

func TestTheBracketingAtTheBeginningIsTheScores(t *testing.T) {
	tr, st := projectOf(t, "0", "0")
	skipped := map[string]int{}
	got := readBracketing(tr, st, skipped)
	if got == nil || len(got.brackets) != 3 || len(got.subs) != 2 || len(got.braces) != 0 {
		t.Fatalf("read as %+v", got)
	}
	if len(skipped) != 0 {
		t.Errorf("and it was said to be lost: %v", skipped)
	}

	// The same thing further on is a change partway through: not read, and
	// noted as something drawn another way and nothing lost.
	tr, st = projectOf(t, "64", "0")
	skipped = map[string]int{}
	if got := readBracketing(tr, st, skipped); got != nil {
		t.Errorf("a change in the middle was read as the score's bracketing: %+v", got)
	}
	if skipped[bracketsMidFlow] != 1 || !drawnOurWay[bracketsMidFlow] {
		t.Errorf("it is noted as %v, and counted as lost: %v", skipped, !drawnOurWay[bracketsMidFlow])
	}

	// And a part's own bracketing says nothing about the score.
	tr, st = projectOf(t, "0", "7")
	skipped = map[string]int{}
	if got := readBracketing(tr, st, skipped); got != nil || len(skipped) != 0 {
		t.Errorf("a part's bracketing was read as %+v, with %v said", got, skipped)
	}
}

func TestTheStavesComeInTheOrderTheScoreHasItsPlayers(t *testing.T) {
	// The score's order: horn one, horn two, trombone, violin. The flow was
	// given the second horn last, and a player the score does not list.
	tr, _ := projectOf(t, "0", "0", "10", "33", "14", "27")
	staves := []*stave{
		{playerID: "10", player: "Horn 1"}, {playerID: "14", player: "Trombone"},
		{playerID: "27", player: "Violin", stave: "upper"}, {playerID: "27", player: "Violin", stave: "lower"},
		{playerID: "99", player: "Somebody"}, {playerID: "33", player: "Horn 2"},
	}
	inScoreOrder(tr, staves)
	var got []string
	for i, st := range staves {
		got = append(got, st.player+st.stave)
		if st.order != i {
			t.Errorf("%s says it is at %d and is at %d", st.player, st.order, i)
		}
	}
	want := "Horn 1, Horn 2, Trombone, Violinupper, Violinlower, Somebody"
	if strings.Join(got, ", ") != want {
		t.Errorf("the staves are %s, want %s", strings.Join(got, ", "), want)
	}
}

func TestThePlayerGroupsSayTheOrderWhereTheyAreKept(t *testing.T) {
	// The Nachtlied, cut down: the project's list has the soprano, then the
	// violin, then the alto added later; the outermost group has the two
	// voices together over the violin. A player the group leaves out still
	// comes after the ones it names, in the list's order.
	e := newEnc()
	var list []int32
	for _, id := range []string{"14", "15", "20", "30"} {
		list = append(list, e.node("scorePlayer", e.leaf("playerID", id)))
	}
	root := e.node("kScore",
		e.list("scorePlayers", list...),
		e.node("scorePlayerGroups", e.node("array",
			e.node("scorePlayerGroup",
				e.leaf("groupID", "3"), e.leaf("playerIDs", "15")),
			e.node("scorePlayerGroup",
				e.leaf("groupID", "-1"), e.leaf("playerIDs", "14,20,15")))))
	tr, err := decodeDTN(e.bytes(root))
	if err != nil {
		t.Fatal(err)
	}
	staves := []*stave{
		{playerID: "14", player: "Soprano"}, {playerID: "15", player: "Violin I"},
		{playerID: "30", player: "Piano"}, {playerID: "20", player: "Alto"},
	}
	inScoreOrder(tr, staves)
	var got []string
	for _, st := range staves {
		got = append(got, st.player)
	}
	if want := "Soprano, Alto, Violin I, Piano"; strings.Join(got, ", ") != want {
		t.Errorf("the staves are %s, want %s", strings.Join(got, ", "), want)
	}
}
