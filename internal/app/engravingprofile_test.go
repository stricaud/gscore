/*
 * engravingprofile_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/format/gscore"
)

// noProfiles puts the settings back to holding none, before a test and
// after it: they are one person's, and every test here is that person.
func noProfiles(t *testing.T) {
	t.Helper()
	clear := func() {
		st := loadSettings()
		st.EngravingProfiles, st.EngravingDefault = nil, ""
		_ = saveSettings(st)
	}
	clear()
	t.Cleanup(clear)
}

// engravingNow is everything the window is told.
type engravingNow struct {
	Knobs    []engravingKnob `json:"knobs"`
	Profiles []string        `json:"profiles"`
	Profile  string          `json:"profile"`
	Default  string          `json:"default"`
	Using    string          `json:"using"`
	Missing  bool            `json:"missing"`
}

func (e engravingNow) knob(name string) engravingKnob {
	for _, k := range e.Knobs {
		if k.Name == name {
			return k
		}
	}
	return engravingKnob{}
}

func engravingOf(t *testing.T, h *harness) engravingNow {
	t.Helper()
	var out engravingNow
	if err := json.Unmarshal([]byte(h.get("/api/engraving")), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// What a score is engraved by can be kept under a name, and the score then
// follows that profile instead of carrying the numbers itself.
func TestWhatAScoreIsEngravedByCanBeKeptAsAProfile(t *testing.T) {
	noProfiles(t)
	h := newHarness(t)
	house := engrave.DefaultOptions().Spacings.SlurRise

	h.post("/api/engraving?slurRise=2.6&staffGap=9")
	h.post("/api/engravingprofile?save=Band+parts")

	now := engravingOf(t, h)
	if len(now.Profiles) != 1 || now.Profiles[0] != "Band parts" || now.Profile != "Band parts" || now.Using != "Band parts" {
		t.Fatalf("after keeping it: profiles %v, the score asks for %q and is on %q", now.Profiles, now.Profile, now.Using)
	}
	// The numbers are the profile's now and not the score's own: the page
	// is as it was, and nothing is marked as set by this score.
	k := now.knob("slurRise")
	if k.Value != 2.6 || k.Set || k.Default != 2.6 || k.House != house {
		t.Errorf("slurRise reads %v (own: %v), falls back to %v, house %v", k.Value, k.Set, k.Default, k.House)
	}
	if len(h.app.score.Engraving) != 0 {
		t.Errorf("the score still carries what was kept: %v", h.app.score.Engraving)
	}
	// Only what differs from gscore's own style is kept.
	kept := loadSettings().EngravingProfiles["Band parts"]
	if len(kept) != 2 || kept["slurRise"] != 2.6 || kept["staffGap"] != 9 {
		t.Errorf("the profile holds %v", kept)
	}
	// And it is what the engraver draws by, wherever it is asked.
	if got := engrave.Engrave(h.app.score, engrave.DefaultOptions()); got == nil {
		t.Fatal("nothing engraved")
	}
	opt := engrave.WithProfile(engrave.DefaultOptions(), scoreProfile(h.app.score))
	if opt.Spacings.SlurRise != 2.6 || opt.Spacings.StaffGap != 9 {
		t.Errorf("the engraver is handed %v and %v", opt.Spacings.SlurRise, opt.Spacings.StaffGap)
	}
}

// The score's own measurements go over its profile, and emptying one goes
// back to the profile's and not to gscore's.
func TestAScoresOwnMeasurementsGoOverItsProfile(t *testing.T) {
	noProfiles(t)
	h := newHarness(t)
	h.post("/api/engraving?slurRise=2.6")
	h.post("/api/engravingprofile?save=Mine")

	h.post("/api/engraving?slurRise=3.1")
	if k := engravingOf(t, h).knob("slurRise"); k.Value != 3.1 || !k.Set || k.Default != 2.6 {
		t.Errorf("set over the profile, slurRise reads %v (own: %v) over %v", k.Value, k.Set, k.Default)
	}
	h.post("/api/engraving?slurRise=")
	if k := engravingOf(t, h).knob("slurRise"); k.Value != 2.6 || k.Set {
		t.Errorf("emptied, slurRise reads %v (own: %v), want the profile's 2.6", k.Value, k.Set)
	}
}

// One profile is the default: every score follows it that does not say
// otherwise, and a score can say otherwise — another profile, or gscore's
// own style and nothing else.
func TestTheDefaultProfileIsWhatAScoreFollows(t *testing.T) {
	noProfiles(t)
	h := newHarness(t)
	house := engrave.DefaultOptions().Spacings.SlurRise
	h.post("/api/engraving?slurRise=2.6")
	h.post("/api/engravingprofile?save=Flat")
	h.post("/api/engraving?slurRise=1.1")
	h.post("/api/engravingprofile?save=Flatter")
	h.post("/api/engravingprofile?default=Flat")

	// A score that names nothing.
	h.post("/api/engraving?profile=")
	now := engravingOf(t, h)
	if now.Profile != "" || now.Default != "Flat" || now.Using != "Flat" || now.knob("slurRise").Value != 2.6 {
		t.Errorf("naming nothing: asks %q, default %q, on %q at %v", now.Profile, now.Default, now.Using, now.knob("slurRise").Value)
	}
	// One that names another.
	h.post("/api/engraving?profile=Flatter")
	if now := engravingOf(t, h); now.Using != "Flatter" || now.knob("slurRise").Value != 1.1 {
		t.Errorf("naming Flatter: on %q at %v", now.Using, now.knob("slurRise").Value)
	}
	// One that wants gscore's own.
	h.post("/api/engraving?profile=" + houseProfile)
	if now := engravingOf(t, h); now.Using != "" || now.knob("slurRise").Value != house {
		t.Errorf("asking for gscore's own: on %q at %v", now.Using, now.knob("slurRise").Value)
	}
	// A profile nobody keeps cannot be chosen, nor made the default.
	h.postFails("/api/engraving?profile=Nobody")
	h.postFails("/api/engravingprofile?default=Nobody")
	h.postFails("/api/engravingprofile?save=")
	h.postFails("/api/engravingprofile?save=@house")
	h.postFails("/api/engravingprofile")
	// No default at all is gscore's own style again.
	h.post("/api/engraving?profile=")
	h.post("/api/engravingprofile?default=")
	if now := engravingOf(t, h); now.Default != "" || now.Using != "" || now.knob("slurRise").Value != house {
		t.Errorf("with no default: default %q, on %q at %v", now.Default, now.Using, now.knob("slurRise").Value)
	}
}

// The name travels in the file and the numbers do not: a profile is its
// owner's, and a score sent to somebody who does not keep it opens in
// their default and still says which it was written in.
func TestAProfilesNameTravelsInTheFile(t *testing.T) {
	noProfiles(t)
	h := newHarness(t)
	h.post("/api/engraving?slurRise=2.6")
	h.post("/api/engravingprofile?save=Hymn+book")
	h.post("/api/engraving?staffGap=8")

	var file bytes.Buffer
	if err := gscore.Write(&file, h.app.score, nil); err != nil {
		t.Fatal(err)
	}
	back, _, err := gscore.Read(bytes.NewReader(file.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if back.EngravingProfile != "Hymn book" || back.Engraving["staffGap"] != 8 {
		t.Errorf("read back: profile %q, own %v", back.EngravingProfile, back.Engraving)
	}
	if _, in := back.Engraving["slurRise"]; in || len(back.Engraving) != 1 {
		t.Errorf("the profile's own numbers were written into the score: %v", back.Engraving)
	}

	// Forgotten here — as on somebody else's machine — the score falls
	// back, says so, and goes on asking for it by name.
	h.post("/api/engravingprofile?delete=Hymn+book")
	now := engravingOf(t, h)
	if !now.Missing || now.Using != "" || now.Profile != "Hymn book" || len(now.Profiles) != 0 {
		t.Errorf("with the profile gone: missing %v, on %q, asks %q, kept %v", now.Missing, now.Using, now.Profile, now.Profiles)
	}
	if k := now.knob("staffGap"); k.Value != 8 || !k.Set {
		t.Errorf("the score's own measurement went with the profile: %v", k.Value)
	}
	h.postFails("/api/engravingprofile?delete=Hymn+book")
}

// Deleting the default leaves no default, not a name that points nowhere.
func TestDeletingTheDefaultLeavesNone(t *testing.T) {
	noProfiles(t)
	h := newHarness(t)
	h.post("/api/engraving?slurRise=2.6")
	h.post("/api/engravingprofile?save=Mine")
	h.post("/api/engravingprofile?default=Mine")
	h.post("/api/engravingprofile?delete=Mine")
	if st := loadSettings(); st.EngravingDefault != "" || len(st.EngravingProfiles) != 0 {
		t.Errorf("after deleting it: default %q, kept %v", st.EngravingDefault, st.EngravingProfiles)
	}
}
