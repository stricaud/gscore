/*
 * quietread_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * A file all of which was read, some of it drawn another way, opens with
 * nothing said in front of it. What was noted is in the log, which is where
 * Help ▸ Lines that could not be read looks.
 */

package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/stricaud/gscore/internal/format/dorico"
)

func TestAReadWithNothingLostIsLoggedAndNotWarnedAbout(t *testing.T) {
	// Drawn differently and nothing else: no warning, and the note kept.
	warning, log := readProblems(&dorico.PartialError{
		Drawn: []string{"adjustments to how a figured bass is drawn (5 of them)"},
	})
	if warning != "" {
		t.Errorf("there is a warning: %q", warning)
	}
	if len(log) != 1 || !strings.HasPrefix(log[0], "adjustments to how a figured bass") {
		t.Errorf("the log holds %q", log)
	}

	// Something lost as well: a warning about that, and both in the log.
	warning, log = readProblems(&dorico.PartialError{
		Skipped: []string{"tuplets (3 of them)"},
		Drawn:   []string{"adjustments to how a figured bass is drawn"},
	})
	if !strings.Contains(warning, "tuplets") || len(log) != 2 {
		t.Errorf("the warning is %q and the log %q", warning, log)
	}

	// And anything that is not a partial read is what it always was.
	warning, log = readProblems(errors.New("no such file"))
	if warning != "no such file" || len(log) != 1 {
		t.Errorf("an ordinary error came out as %q and %q", warning, log)
	}
	if w, l := readProblems(nil); w != "" || l != nil {
		t.Errorf("no error at all came out as %q and %q", w, l)
	}
}
