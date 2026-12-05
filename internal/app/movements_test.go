//go:build !js

/*
 * movements_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A work in several movements opens one movement to a tab.
 *
 * The first stays in the score that opened the file and each of the others
 * becomes a score of its own on the server, in order, called what the
 * movement is called. A book of tunes is not that and stays one document;
 * nothing is split where nobody asked for tabs; a movement already open is
 * not opened twice; and each is offered a name of its own to be saved
 * under, so that fourteen of them are not all saved over one another.
 */

package app

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// movementsOf makes scores called these, each with a note of its own so
// that they can be told apart.
func movementsOf(titles ...string) []*model.Score {
	var out []*model.Score
	for i, title := range titles {
		s := model.NewScore()
		s.Identity.Title = title
		s.Parts[0].Measures[0].Voices[0].Elements = []model.Element{
			&model.Note{Pitch: model.Pitch{Step: model.Step(i % 7), Octave: 4},
				Dur: model.Duration{Num: 1, Den: 1}},
		}
		out = append(out, s)
	}
	return out
}

// openedAs gives the server's first score a file of these scores, as
// opening it does.
func openedAs(s *Server, name string, scores []*model.Score) *App {
	a := s.Default()
	a.lock()
	a.setBook(scores, name, nil)
	a.mu.Unlock()
	return a
}

// tabsOf is what the tab strip would show: every score the server has open,
// in order, by its movement or its file.
func tabsOf(t *testing.T, s *Server) []string {
	t.Helper()
	_, out := do(t, s, http.MethodGet, "/api/sessions")
	var names []string
	for _, raw := range out["sessions"].([]any) {
		one := raw.(map[string]any)
		name, _ := one["movement"].(string)
		if name == "" {
			name, _ = one["filename"].(string)
		}
		names = append(names, name)
	}
	return names
}

func TestTheMovementsOfAWorkOpenOneToATab(t *testing.T) {
	s := testServer(t)
	a := openedAs(s, "/music/Requiem.dorico", movementsOf("Requiem", "Kyrie", "", "Lacrimosa"))

	movements, unopened := a.splitMovements()
	if movements != 4 || unopened != 0 {
		t.Fatalf("%d movements, %d of them not opened", movements, unopened)
	}
	// In order, each called what it is, and one with no title by its number.
	if got := strings.Join(tabsOf(t, s), " | "); got != "Requiem | Kyrie | Movement 3 | Lacrimosa" {
		t.Errorf("the tabs are %s", got)
	}
	// The first is the one score left in the one that opened the file.
	a.mu.RLock()
	left, first := len(a.book), a.score.Identity.Title
	a.mu.RUnlock()
	if left != 1 || first != "Requiem" {
		t.Errorf("the score that opened it holds %d, the first called %q", left, first)
	}
	// And each is the movement it says it is, not a copy of the first.
	for _, app := range s.Apps() {
		app.mu.RLock()
		title, movement := app.score.Identity.Title, app.movement
		tunes := len(app.book)
		app.mu.RUnlock()
		if tunes != 1 || (title != "" && title != movement) {
			t.Errorf("the tab called %q holds %d scores, the one in front called %q", movement, tunes, title)
		}
	}
}

func TestABookOfTunesIsNotCutIntoTabs(t *testing.T) {
	s := testServer(t)
	a := openedAs(s, "/music/jigs.abc", movementsOf("One", "Two", "Three"))
	if movements, _ := a.splitMovements(); movements != 0 {
		t.Errorf("a tune book was read as %d movements", movements)
	}
	if s.Sessions() != 1 {
		t.Errorf("%d scores open, want the one book", s.Sessions())
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if len(a.book) != 3 || a.movement != "" {
		t.Errorf("the book holds %d tunes and is called a movement %q", len(a.book), a.movement)
	}
}

func TestMovementsAreSplitOnlyWhereTabsWereAskedFor(t *testing.T) {
	// One movement is a file of one score, and is not a movement of
	// anything.
	s := testServer(t)
	a := openedAs(s, "/music/Solo.dorico", movementsOf("Solo"))
	if movements, _ := a.splitMovements(); movements != 0 || s.Sessions() != 1 {
		t.Errorf("one score was split into %d, and %d are open", movements, s.Sessions())
	}
	// And a score with no server behind it has nowhere to put them.
	alone := New(model.NewScore(), "")
	alone.lock()
	alone.setBook(movementsOf("A", "B"), "/music/Two.dorico", nil)
	alone.mu.Unlock()
	if movements, _ := alone.splitMovements(); movements != 0 || len(alone.book) != 2 {
		t.Errorf("with no tabs to open them in, %d movements were taken away", movements)
	}
}

func TestAMovementAlreadyOpenIsNotOpenedAgain(t *testing.T) {
	s := testServer(t)
	scores := movementsOf("Requiem", "Kyrie", "Sanctus")
	openedAs(s, "/music/Requiem.dorico", scores).splitMovements()

	// The Kyrie's tab closed, and something written in the Sanctus.
	var kyrie string
	var sanctus *App
	_, out := do(t, s, http.MethodGet, "/api/sessions")
	for _, raw := range out["sessions"].([]any) {
		one := raw.(map[string]any)
		if one["movement"] == "Kyrie" {
			kyrie, _ = one["session"].(string)
		}
	}
	for _, app := range s.Apps() {
		if app.movement == "Sanctus" {
			sanctus = app
		}
	}
	mustPost(t, s, "/api/session?close="+kyrie)
	sanctus.lock()
	sanctus.unsaved = true
	sanctus.mu.Unlock()

	// The file opened again: the Kyrie is back, and nothing else is new.
	opened, unopened := s.openMovements("/music/Requiem.dorico", movementsOf("Requiem", "Kyrie", "Sanctus"), 1, nil)
	if opened != 1 || unopened != 0 {
		t.Fatalf("%d opened and %d not, want the one that was closed", opened, unopened)
	}
	if got := strings.Join(tabsOf(t, s), " | "); got != "Requiem | Sanctus | Kyrie" {
		t.Errorf("the tabs are %s", got)
	}
	// The Sanctus is the one that was open, edits and all.
	sanctus.mu.RLock()
	defer sanctus.mu.RUnlock()
	if !sanctus.unsaved {
		t.Error("the movement that was still open was opened afresh")
	}
}

func TestEachMovementIsSavedUnderANameOfItsOwn(t *testing.T) {
	s := testServer(t)
	openedAs(s, "/music/Requiem.dorico", movementsOf("Requiem", "Dies irae", "Rex: tremendae")).splitMovements()
	var names []string
	for _, app := range s.Apps() {
		names = append(names, app.suggestedName())
	}
	want := "Requiem - 01 Requiem.gscore | Requiem - 02 Dies irae.gscore | Requiem - 03 Rex- tremendae.gscore"
	if got := strings.Join(names, " | "); got != want {
		t.Errorf("they would be saved as\n  %s\nwant\n  %s", got, want)
	}

	// The window says which movement it is, beside the file it came out of.
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/info", nil))
	if !strings.Contains(rec.Body.String(), `"movement":"Requiem"`) {
		t.Error("the first movement does not say it is one")
	}

	// Opening something else in a movement's tab makes it that, and no
	// longer a movement of anything.
	a := s.Default()
	a.lock()
	a.setBook(movementsOf("Another"), "/music/another.abc", nil)
	movement := a.movement
	a.mu.Unlock()
	if movement != "" {
		t.Errorf("after opening another file it is still called %q", movement)
	}
}

func TestClosedMovementsAreAskedBackByTheFile(t *testing.T) {
	s := testServer(t)
	// The server in a test is not on this machine's own address, and
	// reading a path off the disk is refused there before anything.
	if code, _ := do(t, s, http.MethodPost, "/api/session?movements=1&path="+url.QueryEscape("/music/jigs.abc")); code != http.StatusForbidden {
		t.Errorf("answered %d to a server that is not local", code)
	}
	// Not a file of movements: nothing to do, and no complaint.
	first := s.Default()
	first.lock()
	first.local = true
	first.mu.Unlock()
	code, out := do(t, s, http.MethodPost, "/api/session?movements=1&path="+url.QueryEscape("/music/jigs.abc"))
	if code != http.StatusOK || out["opened"] != float64(0) {
		t.Errorf("a tune book answered %d and opened %v", code, out["opened"])
	}
	if code, _ := do(t, s, http.MethodPost, "/api/session?movements=1&path="+url.QueryEscape("/nowhere/at-all.dorico")); code == http.StatusOK {
		t.Error("a file that is not there was opened")
	}
}
