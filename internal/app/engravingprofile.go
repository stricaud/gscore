/*
 * engravingprofile.go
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
	"sort"
	"strings"

	"github.com/stricaud/gscore/internal/engrave"
	"github.com/stricaud/gscore/internal/model"
)

/*
 * Engraving profiles.
 *
 * What a score is engraved by was settled in two places: gscore's own
 * style, and whatever one score said differently, kept in its file. That
 * leaves out the commonest case of all — somebody who wants their slurs a
 * little flatter and their staves a little closer in everything they
 * write, and had to say so again in every score.
 *
 * So there is a layer between the two, and it belongs to the person: a
 * profile is a set of measurements with a name, kept with the settings.
 * One of them can be the default, which every score follows that does not
 * say otherwise; a score can name another, or ask for gscore's own style
 * and nothing else. What one score wants on top of its profile is still
 * the score's own and still travels in its file.
 *
 *     gscore's own style  <  the profile  <  the score's own  <  a part's own
 *
 * A profile holds only what it sets differently from gscore's own style,
 * for the reason a score does: written out in full it would freeze the
 * day's defaults into itself and never see an improvement to them again.
 */

// houseProfile is what a score names to be engraved by gscore's own style
// whatever the person's default is. Not a name a profile can be given.
const houseProfile = "@house"

func init() { engrave.Profile = scoreProfile }

// scoreProfile is the measurements of the profile a score follows.
func scoreProfile(s *model.Score) map[string]float64 {
	_, kept, _ := profileOf(s)
	return kept
}

// profileOf is the profile a score is engraved by: its name, what it
// holds, and whether the score asked for one that is not kept here — in
// which case it is the default that is in use, as for a score that asked
// for nothing.
func profileOf(s *model.Score) (name string, kept map[string]float64, missing bool) {
	st := loadSettings()
	want := ""
	if s != nil {
		want = s.EngravingProfile
	}
	if want == houseProfile {
		return "", nil, false
	}
	if want != "" {
		if kept, ok := st.EngravingProfiles[want]; ok {
			return want, kept, false
		}
		missing = true
	}
	def := defaultProfile(st)
	return def, st.EngravingProfiles[def], missing
}

// defaultProfile is the person's default, where it is still one they keep.
func defaultProfile(st settings) string {
	if _, ok := st.EngravingProfiles[st.EngravingDefault]; ok {
		return st.EngravingDefault
	}
	return ""
}

// profileNames lists the profiles kept, in the order a list shows them.
func profileNames(st settings) []string {
	names := make([]string, 0, len(st.EngravingProfiles))
	for name := range st.EngravingProfiles {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		return strings.ToLower(names[i]) < strings.ToLower(names[j])
	})
	return names
}

// handleEngravingProfile keeps, chooses and forgets profiles.
//
//	POST /api/engravingprofile?save=NAME     what this score is engraved by
//	                                         now, kept under that name; the
//	                                         score follows it from here on
//	POST /api/engravingprofile?default=NAME  the profile every score follows
//	                                         that names no other; empty for
//	                                         gscore's own style
//	POST /api/engravingprofile?delete=NAME   forget one
//
// The answer is what GET /api/engraving answers, as it now stands.
func (a *App) handleEngravingProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()

	a.lock()
	defer a.mu.Unlock()

	st := loadSettings()
	// A copy to write into: what loadSettings hands back shares its maps
	// with what is stored, and a change refused half way must not have
	// happened.
	profiles := make(map[string]map[string]float64, len(st.EngravingProfiles)+1)
	for name, kept := range st.EngravingProfiles {
		profiles[name] = kept
	}

	switch {
	case q.Has("save"):
		name := strings.TrimSpace(q.Get("save"))
		switch {
		case name == "":
			http.Error(w, "a profile needs a name", http.StatusBadRequest)
			return
		case strings.HasPrefix(name, "@") || len([]rune(name)) > 60:
			http.Error(w, "a profile's name is up to sixty letters and does not begin with @",
				http.StatusBadRequest)
			return
		}
		// What the score is engraved by as it stands: its profile with
		// its own measurements over it, less what gscore's own style
		// says anyway.
		_, kept, _ := profileOf(a.score)
		now := engrave.WithProfile(engrave.WithProfile(engrave.DefaultOptions(), kept), a.score.Engraving)
		house := engrave.DefaultOptions()
		holds := map[string]float64{}
		for _, k := range engrave.Knobs {
			if v := k.Get(now); v != k.Get(house) {
				holds[k.Name] = v
			}
		}
		profiles[name] = holds
		// The score follows it from here on, and what it said for itself
		// is in the profile now: left in the score as well it would hide
		// every later change to the profile it has just been saved as.
		a.score.EngravingProfile = name
		a.score.Engraving = nil
		st.EngravingProfiles = profiles
	case q.Has("default"):
		name := strings.TrimSpace(q.Get("default"))
		if name == houseProfile {
			name = ""
		}
		if _, ok := profiles[name]; name != "" && !ok {
			http.Error(w, "there is no engraving profile called "+name, http.StatusBadRequest)
			return
		}
		st.EngravingDefault = name
	case q.Has("delete"):
		name := strings.TrimSpace(q.Get("delete"))
		if _, ok := profiles[name]; !ok {
			http.Error(w, "there is no engraving profile called "+name, http.StatusBadRequest)
			return
		}
		delete(profiles, name)
		st.EngravingProfiles = profiles
		if st.EngravingDefault == name {
			st.EngravingDefault = ""
		}
		// A score that asked for it by name goes on asking: it falls back
		// to the default, and is back in the profile if one of that name
		// is ever kept again.
	default:
		http.Error(w, "say save, default or delete", http.StatusBadRequest)
		return
	}
	// Kept as every other setting is: in memory at once, and on the disk
	// where there is one. Where there is not — a page in a browser — the
	// profiles last as long as the page does, which is still the session
	// somebody is setting a score in.
	_ = saveSettings(st)
	a.writeEngraving(w)
}
