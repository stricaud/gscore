//go:build !js

/*
 * movementsopen_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * How a file of several movements is opened is the person's to say: each
 * in a tab of its own, one under another in one tab, or asked each time —
 * which is what somebody who has never said gets. The setting is kept, and
 * the opening does what it says; where it is to ask, the opening says how
 * many movements there are to ask about and the answer is given after.
 */

package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// opening is a request to open a file from a page that has tabs.
func opening() *http.Request {
	return httptest.NewRequest(http.MethodPost, "/api/openpath?tabs=1", nil)
}

// setting changes one of gscore's settings, as the page does.
func setting(t *testing.T, s *Server, query string) int {
	t.Helper()
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/settings?"+query, nil))
	return rec.Code
}

// infoOf is what a score says about itself.
func infoOf(t *testing.T, s *Server) map[string]any {
	t.Helper()
	_, out := do(t, s, http.MethodGet, "/api/info")
	return out
}

func TestUntilSomebodySaysAFileOfMovementsAsks(t *testing.T) {
	withSettings(t, func() {
		s := testServer(t)
		if got := MovementsOpen(); got != "ask" {
			t.Fatalf("with nothing said the setting is %q", got)
		}
		a := openedAs(s, "/music/Requiem.dorico", movementsOf("Requiem", "Kyrie", "Sanctus"))

		// Nothing is opened in tabs, and the opening says how many there
		// are to ask about.
		movements, _, splittable := a.openedMovements(opening())
		if movements != 0 || splittable != 3 || s.Sessions() != 1 {
			t.Fatalf("%d opened in tabs, %d to ask about, %d scores open", movements, splittable, s.Sessions())
		}
		if got := infoOf(t, s)["splittable"]; got != float64(3) {
			t.Errorf("the score says %v could be opened in tabs", got)
		}

		// Answered "in tabs": they are, and there is nothing left to ask.
		if code, out := do(t, s, http.MethodPost, "/api/movements?how=tabs"); code != http.StatusOK || out["movements"] != float64(3) {
			t.Fatalf("answered %d: %v", code, out)
		}
		if got := strings.Join(tabsOf(t, s), " | "); got != "Requiem | Kyrie | Sanctus" {
			t.Errorf("the tabs are %s", got)
		}
		if _, asked := infoOf(t, s)["splittable"]; asked {
			t.Error("it is still to be asked about")
		}
	})
}

func TestMovementsLeftOneUnderAnotherAreNotAskedAboutAgain(t *testing.T) {
	withSettings(t, func() {
		s := testServer(t)
		a := openedAs(s, "/music/Requiem.dorico", movementsOf("Requiem", "Kyrie"))
		if code, _ := do(t, s, http.MethodPost, "/api/movements?how=together"); code != http.StatusOK {
			t.Fatalf("answered %d", code)
		}
		if _, asked := infoOf(t, s)["splittable"]; asked || s.Sessions() != 1 {
			t.Errorf("still to be asked about, or split: %d scores open", s.Sessions())
		}
		a.mu.RLock()
		held := len(a.book)
		a.mu.RUnlock()
		if held != 2 {
			t.Errorf("the one tab holds %d movements", held)
		}
		// Another file opened in that tab is asked about in its turn.
		openedAs(s, "/music/Mass.dorico", movementsOf("Kyrie", "Gloria", "Credo"))
		if got := infoOf(t, s)["splittable"]; got != float64(3) {
			t.Errorf("the next file says %v", got)
		}
		if code, _ := do(t, s, http.MethodPost, "/api/movements?how=sideways"); code != http.StatusBadRequest {
			t.Errorf("an answer that is not one answered %d", code)
		}
	})
}

func TestTheSettingDecidesWithoutAsking(t *testing.T) {
	withSettings(t, func() {
		s := testServer(t)
		// In tabs, always.
		if code := setting(t, s, "movements=tabs"); code != http.StatusOK {
			t.Fatalf("the setting answered %d", code)
		}
		a := openedAs(s, "/music/Requiem.dorico", movementsOf("Requiem", "Kyrie", "Sanctus"))
		movements, _, splittable := a.openedMovements(opening())
		if movements != 3 || splittable != 0 || s.Sessions() != 3 {
			t.Errorf("%d in tabs, %d to ask about, %d scores open", movements, splittable, s.Sessions())
		}

		// One under another, always: nothing opened and nothing to ask.
		setting(t, s, "movements=together")
		other := testServer(t)
		b := openedAs(other, "/music/Mass.dorico", movementsOf("Kyrie", "Gloria"))
		movements, _, splittable = b.openedMovements(opening())
		if movements != 0 || splittable != 0 || other.Sessions() != 1 {
			t.Errorf("%d in tabs, %d to ask about, %d scores open", movements, splittable, other.Sessions())
		}
		if _, asked := infoOf(t, other)["splittable"]; asked {
			t.Error("and it is to be asked about all the same")
		}

		// Back to asking, and the settings say which it is.
		setting(t, s, "movements=ask")
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/settings", nil))
		var kept map[string]any
		json.Unmarshal(rec.Body.Bytes(), &kept)
		if kept["movements"] != "ask" {
			t.Errorf("the settings say %v", kept["movements"])
		}
		if code := setting(t, s, "movements=sometimes"); code != http.StatusBadRequest {
			t.Errorf("a setting that is not one answered %d", code)
		}
	})
}

func TestAPageWithNoTabsIsNotAskedAndNotSplit(t *testing.T) {
	withSettings(t, func() {
		s := testServer(t)
		setting(t, s, "movements=tabs")
		a := openedAs(s, "/music/Requiem.dorico", movementsOf("Requiem", "Kyrie"))
		plain := httptest.NewRequest(http.MethodPost, "/api/openpath", nil)
		if movements, _, splittable := a.openedMovements(plain); movements != 0 || splittable != 0 || s.Sessions() != 1 {
			t.Errorf("%d in tabs, %d to ask about, %d scores open", movements, splittable, s.Sessions())
		}
		// A book of tunes is never asked about.
		openedAs(s, "/music/jigs.abc", movementsOf("One", "Two"))
		if _, asked := infoOf(t, s)["splittable"]; asked {
			t.Error("a tune book is to be asked about")
		}
	})
}
