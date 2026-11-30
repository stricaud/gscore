//go:build !js

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stricaud/gscore/internal/model"
)

// The cursor glides from one note to the next, and jumps where a repeat
// goes back, rather than sliding back across the music it has played.
func TestTheFilmsCursorGlidesAndJumpsBack(t *testing.T) {
	f := &film{path: []cursorPoint{{0, 10}, {1, 20}, {2, 30}, {3, 10}, {4, 20}}}
	for _, c := range []struct{ t, want float64 }{
		{0, 10}, {0.5, 15}, {1.5, 25}, {2.5, 30}, {3.5, 15}, {9, 20},
	} {
		if got := f.cursorAt(c.t); got != c.want {
			t.Errorf("at %.1fs the cursor is at %.1f, want %.1f", c.t, got, c.want)
		}
	}
}

// How far a film has got is said as a percentage of its frames.
func TestTheFilmSaysHowFarItHasGot(t *testing.T) {
	var p progress
	p.set("sound", 0, 1)
	if ph, pct := p.percent(); ph != "sound" || pct != 0 {
		t.Errorf("making the sound: %s %d", ph, pct)
	}
	p.set("frames", 300, 1200)
	if _, pct := p.percent(); pct != 25 {
		t.Errorf("a quarter of the frames is %d%%", pct)
	}
	p.set("frames", 1200, 1200)
	if _, pct := p.percent(); pct != 99 {
		t.Errorf("all the frames, before the film is finished, is %d%%", pct)
	}
}

// The window can ask whether a film can be made, and is told what to
// install where it cannot.
func TestTheWindowCanAskWhetherAVideoCanBeMade(t *testing.T) {
	h := newHarness(t)
	var d struct {
		Missing []string `json:"missing"`
		Install string   `json:"install"`
	}
	if err := json.Unmarshal([]byte(h.get("/api/videotools")), &d); err != nil {
		t.Fatal(err)
	}
	if d.Missing == nil {
		t.Error("missing is not a list")
	}
	if len(d.Missing) > 0 && d.Install == "" {
		t.Error("something is missing and nothing says how to install it")
	}
}

// gscore opened from the Finder is given the system's folders to look in and
// no others, and the programs a package manager installed are in none of
// them: they are found all the same.
func TestProgramsAreFoundWhereThePathDoesNotLook(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a program is a script here, which Windows does not run")
	}
	brew, home := t.TempDir(), t.TempDir()
	write := func(path string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(brew, "ffmpeg"), 0o755)
	write(filepath.Join(brew, "rsvg-convert"), 0o755)
	write(filepath.Join(brew, "notes.txt"), 0o644)
	write(filepath.Join(home, "bin", "brew"), 0o755)
	os.Mkdir(filepath.Join(brew, "folder"), 0o755)

	old := programFolders
	t.Cleanup(func() { programFolders = old })
	programFolders = []string{filepath.Join(t.TempDir(), "nothing here"), brew, "~/bin"}
	t.Setenv("HOME", home)
	// The PATH a window is opened with, which has neither.
	t.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin")

	ffmpeg, rsvg, missing := videoTools()
	if ffmpeg != filepath.Join(brew, "ffmpeg") || rsvg != filepath.Join(brew, "rsvg-convert") || len(missing) != 0 {
		t.Errorf("found %q and %q, missing %v", ffmpeg, rsvg, missing)
	}
	if got := findProgram("brew"); got != filepath.Join(home, "bin", "brew") {
		t.Errorf("brew in the home folder is found at %q", got)
	}
	// What cannot be run is not a program, and what is not there is not found.
	for _, name := range []string{"notes.txt", "folder", "gscore-no-such-program"} {
		if got := findProgram(name); got != "" {
			t.Errorf("%s is found at %q", name, got)
		}
	}
	// The PATH is asked first.
	first := t.TempDir()
	write(filepath.Join(first, "ffmpeg"), 0o755)
	t.Setenv("PATH", first)
	if got := findProgram("ffmpeg"); got != filepath.Join(first, "ffmpeg") {
		t.Errorf("ffmpeg on the PATH and elsewhere is found at %q", got)
	}

	// Where they are in none of these, the film says what is missing.
	programFolders = nil
	t.Setenv("PATH", t.TempDir())
	if _, _, missing := videoTools(); len(missing) != 2 {
		t.Errorf("with neither anywhere, missing is %v", missing)
	}
}

// The keys sounding are pressed, in their staff's colour.
func TestTheFilmsPianoPressesTheKeysSounding(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1040, 100))
	drawKeys(img, img.Bounds(), map[int]int{60: 1})
	// Middle C is the 24th white key from A0: at 23.5 keys of 20 pixels.
	if c := img.RGBAAt(23*20+10, 90); c != videoHands[1] {
		t.Errorf("middle C is %v, want the second staff's colour", c)
	}
	if c := img.RGBAAt(22*20+10, 90); c != videoWhite {
		t.Errorf("the B below it is %v, want an unpressed key", c)
	}
}

// The piano is there unless it is asked not to be, and the music has its
// room where it is not.
func TestAFilmCanBeMadeWithoutThePiano(t *testing.T) {
	if rec := readRecording(map[string][]string{}); rec.NoPiano {
		t.Error("nothing said, and the film has no piano")
	}
	if rec := readRecording(map[string][]string{"piano": {"1"}}); rec.NoPiano {
		t.Error("piano=1, and the film has no piano")
	}
	if rec := readRecording(map[string][]string{"piano": {"0"}}); !rec.NoPiano {
		t.Error("piano=0, and the film still has its piano")
	}
	if with, without := filmRoom(true), filmRoom(false); without-with != videoKeys || without != videoH-2*videoMargin {
		t.Errorf("the music has %d pixels with the piano and %d without", with, without)
	}

	// A frame while middle C sounds, with the keys and without them.
	blank := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	st := &stamp{word: blank}
	for k := 0; k < stampFrames; k++ {
		st.poses = append(st.poses, blank)
	}
	page := image.NewRGBA(image.Rect(0, 0, videoBand, 100))
	for i := range page.Pix {
		page.Pix[i] = 255
	}
	frameOf := func(piano bool) *image.RGBA {
		f := &film{
			pb:    Playback{Events: []Event{{Start: 0, Dur: 1, MIDI: 60}}},
			scale: 10, top: videoMargin, tall: 100, wide: videoBand,
			bands: map[int]*image.RGBA{0: page}, stamp: st,
			path: []cursorPoint{{0, 50}}, piano: piano,
		}
		frame := image.NewRGBA(image.Rect(0, 0, videoW, videoH))
		f.draw(frame, 0.5)
		return frame
	}
	// Middle C is the 24th white key of 52, across the frame less its margins.
	key := float64(videoW-2*videoMargin) / 52
	x, y := videoMargin+int(23.5*key), videoH-30
	if c := frameOf(true).RGBAAt(x, y); c != videoHands[0] {
		t.Errorf("with the piano, middle C is %v, want the first staff's colour", c)
	}
	without := frameOf(false)
	for y := videoH - videoKeys - 10; y < videoH; y++ {
		for x := 0; x < videoW; x++ {
			if c := without.RGBAAt(x, y); c != videoPaper {
				t.Fatalf("without the piano, something is drawn at %d,%d: %v", x, y, c)
			}
		}
	}
}

// A whole film, where the machine can make one: a short one, of a bar.
func TestAFilmIsMade(t *testing.T) {
	_, _, missing := videoTools()
	font := os.Getenv("GSCORE_TEST_SOUNDFONT")
	if len(missing) > 0 || font == "" {
		t.Skip("needs ffmpeg, rsvg-convert and GSCORE_TEST_SOUNDFONT")
	}
	s := model.NewScore()
	q := model.Duration{Num: 1, Den: 4}
	var els []model.Element
	for _, st := range []model.Step{model.StepC, model.StepE, model.StepG, model.StepC} {
		els = append(els, &model.Note{Pitch: model.Pitch{Step: st, Octave: 4}, Dur: q})
	}
	s.Parts[0].Measures = []*model.Measure{{Voices: []*model.Voice{{Elements: els}}}}
	var buf bytes.Buffer
	if err := recordVideo(context.Background(), &buf, s,
		recording{Font: font, SampleRate: 44100}); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "film.mp4")
	os.WriteFile(out, buf.Bytes(), 0o600)
	probe, err := exec.Command("ffprobe", "-v", "error", "-show_entries",
		"stream=codec_name", "-of", "csv=p=0", out).Output()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(probe, []byte("h264")) || !bytes.Contains(probe, []byte("aac")) {
		t.Errorf("the film is not H.264 with AAC sound: %s", probe)
	}
}
