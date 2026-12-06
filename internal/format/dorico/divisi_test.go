/*
 * divisi_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Where a section divides. Dorico gives the instrument a second staff at
 * the place its own is in — both of them the first staff of the violin —
 * writes the second line of the division there, and marks where it divides
 * and where it comes together on the section's own staff. The second staff
 * is read as a divided section's, drawn only where it plays; the marks say
 * nothing the notes do not, and are not reported as lost.
 */

package dorico

import (
	"bytes"
	"strings"
	"testing"
)

// builtDivided is a violin section for three bars of 4/4, divided in the
// second, its second line on a staff of its own. Without the second staff
// it is a divisi marked on a section with nowhere to divide onto.
func builtDivided(t *testing.T, secondStaff bool) []byte {
	t.Helper()
	e := newEnc()
	block := func(id, kind string, events ...int32) int32 {
		return e.node("block",
			e.leaf("blockID", id),
			e.leaf("parentEventStreamType", kind),
			e.node("events", events...))
	}
	note := func(at, dur, pitch string) int32 {
		return e.node("NoteEventDefinition",
			e.leaf("position", at), e.leaf("duration", dur), e.leaf("pitch", pitch))
	}
	divisi := func(at string) int32 {
		return e.node("DivisiEventDefinition",
			e.leaf("position", at), e.leaf("duration", "0"))
	}
	stave := func(stream, stave string) int32 {
		return e.node("staveStreamInfo",
			e.leaf("staveStreamID", stream), e.leaf("instrumentID", "0"),
			e.leaf("nthStaveInInstrument", "0"), e.leaf("staveID", stave),
			e.leaf("ossia", "kNone"))
	}
	voice := func(stream, stave string) int32 {
		return e.node("voiceStreamInfo",
			e.leaf("voiceStreamID", stream), e.leaf("instrumentID", "0"),
			e.leaf("defaultLogicalStaveID", stave))
	}
	stream := func(id, instance, kind string) int32 {
		return e.node("eventStream",
			e.leaf("streamID", id), e.leaf("blockInstanceIDs", instance),
			e.leaf("eventStreamType", kind))
	}
	instance := func(id, block string) int32 {
		return e.node("blockInstance",
			e.leaf("blockInstanceID", id), e.leaf("blockID", block),
			e.leaf("position", "0"))
	}
	timeSig := e.node("BarDivisionElementDefinition",
		e.leaf("elementID", "1"),
		e.node("barDivisionData", e.node("timeSignature",
			e.node("timeSignaturesAndDivisions", e.node("timeSignatureAndDivision",
				e.node("timeSignature",
					e.leaf("numerator", "4"), e.leaf("denominator", "4")))))))

	staves := []int32{stave("10", "0")}
	voices := []int32{voice("1", "0")}
	streams := []int32{
		stream("1", "100", "kVoiceStream"),
		stream("10", "110", "kInstrumentStaveStream"),
		stream("0", "200", "kGlobalTimebaseStream"),
	}
	if secondStaff {
		staves = append(staves, stave("11", "1"))
		voices = append(voices, voice("2", "1"))
		streams = append(streams, stream("2", "101", "kVoiceStream"))
	}
	flow := e.node("flow",
		e.leaf("flowID", "0"),
		e.leaf("flowName", "A movement"),
		e.list("flowPlayers", e.node("flowPlayer",
			e.leaf("playerID", "0"),
			e.list("flowPlayerInstruments", e.node("flowPlayerInstrument",
				e.leaf("instrumentID", "0"),
				e.list("staveStreamInfos", staves...),
				e.list("voiceStreamInfos", voices...))))),
		e.list("elementTables", e.node("BarDivisionElementTableDefinition",
			e.node("array", timeSig))),
		e.list("blocks",
			block("30", "kVoiceStream", note("0", "12", "76")),
			block("31", "kVoiceStream", note("4", "4", "72")),
			block("40", "kInstrumentStaveStream", divisi("4"), divisi("8")),
			block("20", "kGlobalTimebaseStream", e.node("BarDivisionEventDefinition",
				e.leaf("position", "0"), e.leaf("duration", "0"),
				e.leaf("barDivisionElementID", "1")))),
		e.list("blockInstances",
			instance("100", "30"), instance("101", "31"),
			instance("110", "40"), instance("200", "20")),
		e.list("eventStreams", streams...))
	root := e.node("kScore",
		e.leaf("fileVersion", "1.1417"),
		e.list("scorePlayers", e.node("scorePlayer",
			e.leaf("playerID", "0"), e.leaf("baseName", "Violin I"))),
		e.list("flows", flow))
	return project(e.bytes(root), "")
}

func TestASectionDividesOntoAStaffOfItsOwn(t *testing.T) {
	scores, err := Import(bytes.NewReader(builtDivided(t, true)))
	if len(scores) == 0 {
		t.Fatalf("nothing was read: %v", err)
	}
	if pe, ok := err.(*PartialError); ok && strings.Contains(strings.Join(pe.Details(), " "), "divisi") {
		t.Errorf("the division is reported as lost: %v", pe.Details())
	}
	s := scores[0]
	if len(s.Parts) != 2 {
		t.Fatalf("%d staves, want the section's and its division's", len(s.Parts))
	}
	if s.Parts[0].Divisi || !s.Parts[1].Divisi {
		t.Errorf("the staves say divisi %v and %v, want the second only",
			s.Parts[0].Divisi, s.Parts[1].Divisi)
	}
	if got := notesOf(t, s.Parts[1], 1); got != "C5/1/1 |" {
		t.Errorf("the division's bar reads %q", got)
	}
}

func TestADivisiWithNowhereToDivideIsSaid(t *testing.T) {
	_, err := Import(bytes.NewReader(builtDivided(t, false)))
	pe, ok := err.(*PartialError)
	if !ok || !strings.Contains(strings.Join(pe.Details(), " "), "divisi") {
		t.Errorf("a division with no staff to divide onto reported %v", err)
	}
}

func TestAGrandStaffIsNotADivision(t *testing.T) {
	// A piano's two staves are its first and its second, and neither of
	// them divides anything.
	for i, p := range read(t, builtGrandStaff(t))[0].Parts {
		if p.Divisi {
			t.Errorf("the piano's staff %d is read as a division", i+1)
		}
	}
}
