/*
 * movements.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/stricaud/gscore/internal/model"
)

// A work in several movements, each in a tab of its own.
//
// A file can hold more than one score, and there are two reasons it might.
// A tune book holds two hundred jigs, which are read down the page one
// after another and are one document: see setBook. A Dorico project holds a
// Requiem in fourteen flows, and those are not a list to scroll through.
// Each is a score in its own right, with its own bars numbered from one and
// its own tempo, and somebody working on the Lacrimosa wants the Lacrimosa
// in front of them and the Kyrie a click away, not six thousand bars above.
//
// So where the page has tabs to put them in, the movements of such a file
// are opened one to a tab: the first in the tab that opened the file, and
// each of the others as a score of its own on the server, which the tab
// strip then finds and gives a tab. Where there are no tabs — a script
// talking to the server, the editor embedded in a page — nothing is split,
// because a movement nobody can reach is a movement lost.

// isMovementsName says a file of several scores is one work in several
// movements, and not a book of tunes.
func isMovementsName(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".dorico")
}

// movementTitle is what a movement is called in its tab: its own title, or
// its number where it has none.
func movementTitle(s *model.Score, nth int) string {
	if t := strings.TrimSpace(s.Identity.Title); t != "" {
		return t
	}
	return fmt.Sprintf("Movement %d", nth)
}

// takeMovements keeps the first movement of the file just opened in this
// score and hands back the others, to be opened in tabs of their own. Nil
// where the file is not one of movements. The caller holds the lock.
func (a *App) takeMovements() []*model.Score {
	if len(a.book) < 2 || !isMovementsName(a.filename) || a.server == nil {
		return nil
	}
	rest := a.book[1:]
	a.book = a.book[:1:1]
	a.current = 0
	a.movement, a.movementAt = movementTitle(a.book[0], 1), 1
	return rest
}

// openMovements gives each of a file's other movements a score of its own
// on the server, in order, and says how many it could not.
//
// The caller does not hold the lock: the server's is taken here, and it is
// always taken before a score's.
func (a *App) openMovements(rest []*model.Score, filename string) (unopened int) {
	if len(rest) == 0 || a.server == nil {
		return 0
	}
	_, unopened = a.server.openMovements(filename, rest, 2)
	return unopened
}

// openMovements opens movements of a file as scores of their own, the
// first of those given being the nth of the file. It says how many it
// opened and how many it could not: the server has a limit on how many
// scores it holds, and stops at it.
//
// One that is open already — the same file, the same movement — is left as
// it is. Opening a file a second time does not give anybody a second copy
// of what they are working on.
func (s *Server) openMovements(filename string, scores []*model.Score, nth int) (opened, unopened int) {
	if s.newApp == nil {
		return 0, len(scores)
	}
	for i, sc := range scores {
		at := nth + i
		if s.hasMovement(filename, at) {
			continue
		}
		next := s.newApp()
		next.lock()
		next.setBook([]*model.Score{sc}, filename, nil)
		next.movement, next.movementAt = movementTitle(sc, at), at
		next.mu.Unlock()
		if _, err := s.adopt(next); err != nil {
			return opened, len(scores) - i
		}
		opened++
	}
	return opened, 0
}

// reopenMovements opens the movements of a file that are not open, for a
// file some of whose movements are: the tabs that were closed, back, and
// the ones still open left exactly as they are, edits and all.
func (s *Server) reopenMovements(path string) (int, error) {
	first := s.Default()
	if !isMovementsName(path) {
		return 0, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	scores, err := first.readScores(path, data, "")
	if len(scores) == 0 {
		return 0, err
	}
	opened, _ := s.openMovements(path, scores, 1)
	return opened, nil
}

// splitMovements is the two together, for a score that has just been
// opened. The caller does not hold the lock.
func (a *App) splitMovements() (movements, unopened int) {
	a.lock()
	rest := a.takeMovements()
	filename := a.filename
	a.mu.Unlock()
	if len(rest) == 0 {
		return 0, 0
	}
	return 1 + len(rest), a.openMovements(rest, filename)
}

// movementSuffix is what tells one movement's file from another's when
// they are saved: " - 02 Kyrie" after the name of the file they came out
// of. Empty for a score that is not a movement. The caller holds the lock.
func (a *App) movementSuffix() string {
	if a.movement == "" {
		return ""
	}
	return fmt.Sprintf(" - %02d %s", a.movementAt, madeFileName(a.movement))
}

// hasMovement says whether a movement of a file is open already.
func (s *Server) hasMovement(filename string, nth int) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, got := range s.sessions {
		got.app.mu.RLock()
		same := got.app.filename == filename && got.app.movementAt == nth
		got.app.mu.RUnlock()
		if same {
			return true
		}
	}
	return false
}

// adopt takes in a score made somewhere else as one of the server's own,
// under a name of its own. It is not filed under its file: several
// movements come out of one, and the file is found by the first of them.
func (s *Server) adopt(app *App) (string, error) {
	token, err := newToken()
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.most > 0 && len(s.sessions) >= s.most {
		if !s.evictOneLocked() {
			return "", fmt.Errorf(
				"there are already %d scores open, and every one of them has "+
					"unsaved changes", len(s.sessions))
		}
	}
	now := time.Now()
	s.sessions[token] = &session{app: app, token: token, used: now, opened: now}
	return token, nil
}
