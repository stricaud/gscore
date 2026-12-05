/*
 * makefont.go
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
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/stricaud/gscore/internal/model"
	takes "github.com/stricaud/gscore/internal/recording"
	"github.com/stricaud/gscore/internal/sf2"
	"github.com/stricaud/gscore/internal/synth"
)

// Making a soundfont out of notes somebody recorded.
//
// The three parts of it were already here and had never met: the page
// listens and sends a take (see handleTake), package recording says which
// note a take is and where it can loop, and package sf2 writes the file.
// This is where they are put together: the takes come in, each is read the
// same way it was read when it was shown to the person who played it, they
// are laid out along the keyboard, and what comes out is a soundfont in the
// folder the others are in.
//
// A soundfont made here holds one instrument or several. One is what
// recording makes; several is what combining makes, and is one file to hand
// to somebody or to play a whole score through, each staff by the
// instrument in it that the staff is scored for.

// madeNote is one recording as it sits in the soundfont: which note it is
// and the keys it answers to.
type madeNote struct {
	Key  int    `json:"key"`
	Name string `json:"name"`
	// Lo and Hi are the keys played from this recording, inclusive.
	Lo int `json:"lo"`
	Hi int `json:"hi"`
	// Loop says a held key holds the note; without one it lasts as long as
	// the recording did.
	Loop bool `json:"loop"`
}

// madeInstrument is one instrument as it was recorded: what it is called,
// which instrument it is, and its notes, lowest first and one to a key.
type madeInstrument struct {
	Name string
	// Sound is the catalogue's id for the instrument this is a recording
	// of — "wind.flutes.flute" — and empty where nobody has said. It is
	// what puts the instrument where a staff scored for one will find it.
	Sound string
	Takes []takes.Take
}

// recordedMark is how a soundfont says it was recorded here. It opens the
// file's comment, which every soundfont editor shows and nothing plays;
// under it is a line for each instrument, which instrument it is and what
// it is called with a tab between.
const recordedMark = "Recorded with gscore"

// madeRelease is how long a note takes to fade once its key is let go, in
// seconds. Not nothing: a recording cut off where the key came up stops on
// whatever the wave happened to be doing, and that is a click.
const madeRelease = 0.15

// instrumentOfTakes is an instrument made of the notes that were heard.
//
// A take with no pitch in it is left out and counted. There is nowhere on a
// keyboard to put a sound that is not a note.
//
// Two takes of the same note are one too many, and the later is the one
// kept: it is the one somebody played again because the first was not good.
func instrumentOfTakes(name, sound string, heard []takes.Take) (madeInstrument, int, error) {
	byKey := map[int]takes.Take{}
	left := 0
	for _, tk := range heard {
		if tk.Hz <= 0 || len(tk.Data) == 0 {
			left++
			continue
		}
		byKey[tk.Key] = tk
	}
	if len(byKey) == 0 {
		return madeInstrument{}, left, errors.New("no note could be heard in any " +
			"of these recordings, so there is nothing to make an instrument of")
	}
	out := madeInstrument{Name: plainLine(name), Sound: sound}
	for _, tk := range byKey {
		out.Takes = append(out.Takes, tk)
	}
	sort.Slice(out.Takes, func(i, j int) bool { return out.Takes[i].Key < out.Takes[j].Key })
	return out, left, nil
}

// plainLine is a name as it can stand on a line of its own.
func plainLine(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return ' '
		}
		return r
	}, s))
}

// laidOut is an instrument's notes along the keyboard.
//
// Each key is played from the recording nearest to it, shifted. So the
// keyboard is cut halfway between one recorded note and the next, and the
// lowest and highest recordings run on to the ends of it: a key four
// octaves from anything recorded does not sound like the instrument, but it
// sounds, and a staff that plays nothing is the worse answer.
func (in madeInstrument) laidOut() []madeNote {
	notes := make([]madeNote, 0, len(in.Takes))
	for i, tk := range in.Takes {
		lo, hi := 0, 127
		if i > 0 {
			lo = (in.Takes[i-1].Key+tk.Key)/2 + 1
		}
		if i < len(in.Takes)-1 {
			hi = (tk.Key + in.Takes[i+1].Key) / 2
		}
		notes = append(notes, madeNote{
			Key: tk.Key, Name: keyName(tk.Key), Lo: lo, Hi: hi,
			Loop: tk.LoopEnd > tk.LoopStart,
		})
	}
	return notes
}

// noteNames is what an instrument holds, in words: "G4 A4 C5".
func (in madeInstrument) noteNames() []string {
	out := make([]string, 0, len(in.Takes))
	for _, tk := range in.Takes {
		out = append(out, keyName(tk.Key))
	}
	return out
}

// presetPlace is where an instrument is filed in a soundfont: what a staff
// has to ask for to be played by it.
type presetPlace struct{ bank, program int }

// placesFor files the instruments of one soundfont.
//
// A staff is played by the preset whose number is the one its instrument
// has in General MIDI — a flute asks for 73 — and by the first preset in
// the file where there is none: see synth.Font.Lookup. So an instrument
// that says what it is goes at that number, and a staff scored for it finds
// it among the others. A second of the same kind cannot have the number
// too, and goes in the next bank, where other programs can still choose it
// by hand. One that does not say what it is takes the highest number
// nothing else has, out of the way: put at the bottom it would be at the
// piano's number, and every piano staff would be played by it as though it
// had said it was one.
//
// Alone in its file an instrument needs no finding, and is at its own
// number or at nought.
func placesFor(insts []madeInstrument) []presetPlace {
	out := make([]presetPlace, len(insts))
	taken := map[presetPlace]bool{}
	said := make([]bool, len(insts))
	for i, in := range insts {
		p, ok := model.SoundProgram(in.Sound)
		if !ok {
			continue
		}
		said[i] = true
		at := presetPlace{0, int(p)}
		for taken[at] {
			at.bank++
		}
		taken[at] = true
		out[i] = at
	}
	for i := range insts {
		if said[i] {
			continue
		}
		at := presetPlace{0, 127}
		if len(insts) == 1 {
			at.program = 0
		}
		for taken[at] && at.program > 0 {
			at.program--
		}
		taken[at] = true
		out[i] = at
	}
	return out
}

// fontOfInstruments is a soundfont holding these instruments, ready to be
// written.
func fontOfInstruments(name string, insts []madeInstrument) (*sf2.Font, error) {
	if len(insts) == 0 {
		return nil, errors.New("there is no instrument to put in the soundfont")
	}
	font := &sf2.Font{Name: name}
	said := []string{recordedMark}
	for i, at := range placesFor(insts) {
		in := insts[i]
		if len(in.Takes) == 0 {
			return nil, fmt.Errorf("%s has no notes in it", in.Name)
		}
		said = append(said, in.Sound+"\t"+in.Name)
		first := len(font.Samples)
		inst := sf2.Instrument{Name: in.Name}
		for j, n := range in.laidOut() {
			tk := in.Takes[j]
			font.Samples = append(font.Samples, sf2.Sample{
				Name: n.Name, Rate: tk.Rate, Data: tk.Data,
				Root: tk.Key, Cents: tk.Cents,
				LoopStart: tk.LoopStart, LoopEnd: tk.LoopEnd,
			})
			inst.Regions = append(inst.Regions, sf2.Region{
				Sample: first + j, KeyLo: n.Lo, KeyHi: n.Hi, Loop: n.Loop,
				Release: madeRelease,
			})
		}
		font.Instruments = append(font.Instruments, inst)
		font.Presets = append(font.Presets, sf2.Preset{
			Name: in.Name, Bank: at.bank, Program: at.program,
			Zones: []sf2.PresetZone{{Instrument: i}},
		})
	}
	font.Comment = strings.Join(said, "\n")
	return font, nil
}

// soundfontBytes writes a soundfont and reads it back by the synthesiser
// that will play it: a file nothing can open, sitting in the list, is worse
// than being told it could not be made.
func soundfontBytes(name string, insts []madeInstrument) ([]byte, error) {
	font, err := fontOfInstruments(name, insts)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := sf2.Write(&buf, font); err != nil {
		return nil, fmt.Errorf("the soundfont could not be made: %w", err)
	}
	if _, err := synth.LoadFontFrom(bytes.NewReader(buf.Bytes()), name); err != nil {
		return nil, fmt.Errorf("the soundfont that was made cannot be played: %w", err)
	}
	return buf.Bytes(), nil
}

// sentTakes reads the body the page sends: one take after another, each a
// rate and a count of frames as two little-endian 32-bit numbers and then
// that many 16-bit samples.
//
// Each carries its own rate because nothing promises they were all recorded
// at the same one: a microphone unplugged and another plugged in between
// two notes changes it.
func sentTakes(raw []byte) ([][]int16, []int, error) {
	var data [][]int16
	var rates []int
	for len(raw) > 0 {
		if len(raw) < 8 {
			return nil, nil, errors.New("the recordings stop in the middle of one")
		}
		rate := int(binary.LittleEndian.Uint32(raw))
		frames := int(binary.LittleEndian.Uint32(raw[4:]))
		raw = raw[8:]
		if rate < 8000 || rate > 192000 {
			return nil, nil, fmt.Errorf("recording %d says it was made at "+
				"%d samples a second, which no microphone is", len(data)+1, rate)
		}
		if frames <= 0 || frames > len(raw)/2 {
			return nil, nil, errors.New("the recordings stop in the middle of one")
		}
		one := make([]int16, frames)
		for i := range one {
			one[i] = int16(binary.LittleEndian.Uint16(raw[2*i:]))
		}
		raw = raw[2*frames:]
		data = append(data, one)
		rates = append(rates, rate)
	}
	return data, rates, nil
}

// saidSound is which instrument a recording is of: what was said, where it
// is an instrument of pitches the catalogue knows, and failing that what
// its name says — "Ma flûte" is a flute — or nothing.
func saidSound(sound, name string) string {
	if model.SoundKnown(sound) && !model.SoundIsPercussion(sound) {
		return sound
	}
	if got, ok := model.GuessSound(name); ok && !model.SoundIsPercussion(got) {
		return got
	}
	return ""
}

// handleSoundfontMake makes an instrument of the notes in the body and keeps
// it: in a soundfont of its own, or in the one it was opened from.
func (a *App) handleSoundfontMake(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	if !a.canSound() {
		http.Error(w, "only on this machine", http.StatusForbidden)
		return
	}
	q := r.URL.Query()
	name := plainLine(q.Get("name"))
	if name == "" {
		name = "My instrument"
	}
	// A note is a few seconds and an instrument a few dozen notes: tens of
	// megabytes at the very most.
	raw, err := io.ReadAll(io.LimitReader(r.Body, 512<<20))
	if err != nil {
		http.Error(w, "the recordings could not be read: "+err.Error(),
			http.StatusBadRequest)
		return
	}
	data, rates, err := sentTakes(raw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// The notes carried over from an instrument already recorded, where
	// this is one being added to or having a note played again: taken out
	// of its file as they were put in, and not sent back through the page
	// to be read a second time. First, so that a note sent with them takes
	// the place of the one it was played to replace.
	var heard []takes.Take
	if from := q.Get("from"); from != "" {
		was, err := recordedInstrument(from, q.Get("instrument"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		keep := map[int]bool{}
		for _, k := range strings.Split(q.Get("keep"), ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(k)); err == nil {
				keep[n] = true
			}
		}
		for _, tk := range was.Takes {
			if keep[tk.Key] {
				heard = append(heard, tk)
			}
		}
	}
	silent := 0
	for i := range data {
		tk, err := takes.Read(data[i], rates[i])
		if err != nil {
			// Nothing in it. Left out and said, not a reason to refuse
			// the notes that were played.
			silent++
			continue
		}
		heard = append(heard, tk)
	}

	page := a.inBrowser || q.Get("as") == "file"
	var dir, path string
	insts := []madeInstrument{{}}
	at := 0
	switch into := q.Get("into"); {
	case page:
	case into != "":
		// Back into the soundfont it was opened from, in the place it had
		// there, with whatever else that holds left as it is.
		if !a.local {
			http.Error(w, "only on this machine", http.StatusForbidden)
			return
		}
		there, err := recordedInstruments(into)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		insts, at = there, len(there)
		for i, in := range there {
			if in.Name == name {
				at = i
			}
		}
		if at == len(insts) {
			insts = append(insts, madeInstrument{})
		}
		dir, path = filepath.Dir(into), into
	default:
		if dir, err = soundfontDir(); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		var ok bool
		if path, ok = whereToKeep(w, dir, name, q.Get("exists")); !ok {
			return
		}
		// The name inside the file is the name of the file, so that a
		// second "Flute" is "Flute 2" in every list that shows it and not
		// in the folder alone.
		name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	inst, left, err := instrumentOfTakes(name, saidSound(q.Get("sound"), name), heard)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	insts[at] = inst
	file := name
	if path != "" {
		file = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	made, err := soundfontBytes(file, insts)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// In a page there is no disk to keep it on, so the page is handed the
	// file and keeps it in its own store, the way it keeps one it fetched.
	if page {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(made)
		return
	}
	entry, err := keepAndList(path, made)
	if err != nil {
		http.Error(w, "the soundfont could not be kept: "+err.Error(),
			http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{
		"status": "ok", "font": entry, "notes": inst.laidOut(),
		"sound": inst.Sound, "leftOut": left + silent, "dir": dir,
	})
}

// whereToKeep is where a new soundfont of this name goes, and false where
// the answer has been given already and nothing is to be made.
//
// One of this name already there is never written over unasked. Left to
// itself the new one is numbered; asked to ask, the answer is what is there
// and nothing is made; and told to, it takes the other's place — which is
// for whoever has just been told what that would throw away.
func whereToKeep(w http.ResponseWriter, dir, name, how string) (string, bool) {
	own := filepath.Join(dir, madeFileName(name)+".sf2")
	switch {
	case !fileExists(own), how == "replace":
		return own, true
	case how == "ask":
		holds := []string{}
		there, err := recordedInstruments(own)
		for _, in := range there {
			holds = append(holds, in.Name+": "+strings.Join(in.noteNames(), " "))
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]any{
			"exists": true, "name": madeFileName(name), "path": own,
			"recorded": err == nil, "holds": holds,
		})
		return "", false
	}
	return freeSoundfontPath(dir, name), true
}

// keepAndList writes a soundfont where it is to go and answers with it as
// the list of soundfonts will show it.
func keepAndList(path string, made []byte) (installed, error) {
	if err := keepMadeSoundfont(path, made); err != nil {
		return installed{}, err
	}
	// What was read from the one this replaced is not this one.
	fonts.Lock()
	delete(fonts.byPath, path)
	fonts.Unlock()
	entry := installed{
		Path: path, Size: int64(len(made)), Where: "downloaded",
		Name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
	}
	for _, f := range listSoundfonts() {
		if f.Path == path {
			entry = f
		}
	}
	return entry, nil
}

// handleSoundfontCombine puts instruments already recorded into one
// soundfont, each as it is in the file it comes from.
//
// The body says which: {"instruments": [{"font": path, "name": name}]}.
// The files they come from are left as they are. Two of the same name in
// one soundfont would be one instrument twice over to everything that lists
// them, so the second is numbered.
func (a *App) handleSoundfontCombine(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	if !a.local || a.inBrowser {
		http.Error(w, "only on this machine", http.StatusForbidden)
		return
	}
	var asked struct {
		Instruments []struct {
			Font string `json:"font"`
			Name string `json:"name"`
		} `json:"instruments"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&asked); err != nil {
		http.Error(w, "which instruments to combine could not be read: "+
			err.Error(), http.StatusBadRequest)
		return
	}
	if len(asked.Instruments) < 2 {
		http.Error(w, "combining takes two instruments or more",
			http.StatusBadRequest)
		return
	}
	var insts []madeInstrument
	names := map[string]bool{}
	for _, one := range asked.Instruments {
		in, err := recordedInstrument(one.Font, one.Name)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		base := in.Name
		for n := 2; names[in.Name]; n++ {
			in.Name = fmt.Sprintf("%s %d", base, n)
		}
		names[in.Name] = true
		insts = append(insts, in)
	}

	name := plainLine(r.URL.Query().Get("name"))
	if name == "" {
		name = "My instruments"
	}
	dir, err := soundfontDir()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	path, ok := whereToKeep(w, dir, name, r.URL.Query().Get("exists"))
	if !ok {
		return
	}
	made, err := soundfontBytes(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), insts)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	entry, err := keepAndList(path, made)
	if err != nil {
		http.Error(w, "the soundfont could not be kept: "+err.Error(),
			http.StatusInternalServerError)
		return
	}
	// Which of them a staff will not find, for the page to say: one that
	// does not say what it is, or a second of a kind.
	var unfound []string
	for i, at := range placesFor(insts) {
		if insts[i].Sound == "" || at.bank > 0 {
			unfound = append(unfound, insts[i].Name)
		}
	}
	writeJSON(w, map[string]any{
		"status": "ok", "font": entry, "instruments": len(insts),
		"unfound": unfound, "dir": dir,
	})
}

// recordedHere says whether a soundfont was recorded with gscore, and what
// it says about its instruments if it was: a line for each.
//
// Read off the front of the file and not by opening it: the folder also
// holds the ones that were downloaded, and those are a hundred megabytes
// each.
func recordedHere(path string) ([]string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	info, err := sf2.ReadInfo(f)
	if err != nil || !strings.HasPrefix(info.Comment, recordedMark) {
		return nil, false
	}
	lines := strings.Split(info.Comment, "\n")
	return lines[1:], true
}

// recordedInstruments takes the instruments of a soundfont recorded here
// back out of its file, each note as the take it was: where it loops and
// how far off its key it is are what was worked out when it was played, and
// are not worked out again.
//
// One instrument alone in its file is called what the file is called, so
// that renaming the file renames it. Several are called what the file says
// they are, which is the line each has in its comment.
func recordedInstruments(path string) ([]madeInstrument, error) {
	lines, ok := recordedHere(path)
	if !ok {
		return nil, errors.New("that soundfont was not recorded with gscore, " +
			"so there are no notes of yours to take out of it")
	}
	// Read for this and not kept: it is a few megabytes, and the one kept
	// for playing through must not be this one when the file is replaced.
	f, err := synth.LoadFont(path)
	if err != nil {
		return nil, err
	}
	in := f.Instruments()
	out := make([]madeInstrument, 0, len(in))
	for i, one := range in {
		made := madeInstrument{Name: one.Name}
		if len(lines) == len(in) {
			sound, name, _ := strings.Cut(lines[i], "\t")
			if name != "" {
				made.Name = name
			}
			if model.SoundKnown(sound) {
				made.Sound = sound
			}
		}
		if len(in) == 1 {
			made.Name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		}
		for _, rec := range one.Recordings {
			peak := 0
			for _, v := range rec.Data {
				if v < 0 {
					v = -v
				}
				if int(v) > peak {
					peak = int(v)
				}
			}
			made.Takes = append(made.Takes, takes.Take{
				Data: rec.Data, Rate: rec.Rate, Key: rec.Root, Cents: rec.Cents,
				Hz:        440 * math.Pow(2, (float64(rec.Root-69)+float64(rec.Cents)/100)/12),
				LoopStart: rec.LoopStart, LoopEnd: rec.LoopEnd,
				Peak: float64(peak) / 32768,
			})
		}
		sort.SliceStable(made.Takes, func(i, j int) bool {
			return made.Takes[i].Key < made.Takes[j].Key
		})
		out = append(out, made)
	}
	if len(out) == 0 {
		return nil, errors.New("that soundfont has no instrument in it")
	}
	return out, nil
}

// recordedInstrument is one instrument of a soundfont recorded here: the
// one of that name, or the first where no name is given.
func recordedInstrument(path, name string) (madeInstrument, error) {
	all, err := recordedInstruments(path)
	if err != nil {
		return madeInstrument{}, err
	}
	if name == "" {
		return all[0], nil
	}
	for _, in := range all {
		if in.Name == name {
			return in, nil
		}
	}
	return madeInstrument{}, fmt.Errorf("that soundfont has no instrument called %s", name)
}

// recordedEntry is one instrument somebody recorded, as the window lists
// it: where it is kept, what it is called, which instrument it is and the
// notes that were played into it.
type recordedEntry struct {
	// Font is the soundfont it is in and In what that is called. Alone
	// says it is the only instrument there, which is a soundfont that is
	// the instrument and needs no saying.
	Font  string `json:"font"`
	In    string `json:"in"`
	Alone bool   `json:"alone"`
	Name  string `json:"name"`
	// Sound is the catalogue's id for the instrument it is and Is the name
	// of that: "flute". Both empty where nobody has said.
	Sound string   `json:"sound"`
	Is    string   `json:"is"`
	Notes []string `json:"notes"`
}

func entryOf(path string, in madeInstrument, alone bool) recordedEntry {
	is, _ := model.SoundName(in.Sound)
	return recordedEntry{
		Font: path, Alone: alone, Name: in.Name, Sound: in.Sound, Is: is,
		In:    strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
		Notes: in.noteNames(),
	}
}

// handleSoundfontMade lists the instruments already recorded: every
// instrument of every soundfont in the folder that was made here, with its
// notes.
//
// For the window that records another, so that what is there can be seen
// before a name is chosen for the new one. With font it answers about one
// of them: see oneRecorded.
func (a *App) handleSoundfontMade(w http.ResponseWriter, r *http.Request) {
	if font := r.URL.Query().Get("font"); font != "" {
		a.oneRecorded(w, r, font)
		return
	}
	out := []recordedEntry{}
	dir := ""
	// On this machine only, and never in a page, which has no folder.
	if a.local && !a.inBrowser {
		dir, _ = soundfontDir()
		for _, f := range diskSoundfonts() {
			if filepath.Dir(f.Path) != dir {
				continue
			}
			insts, err := recordedInstruments(f.Path)
			if err != nil {
				continue
			}
			for _, in := range insts {
				out = append(out, entryOf(f.Path, in, len(insts) == 1))
			}
		}
		// By the soundfont and then as the soundfont has them, the ones
		// alone in theirs first: instruments, and then the files that
		// gather them.
		sort.SliceStable(out, func(i, j int) bool {
			if out[i].Alone != out[j].Alone {
				return out[i].Alone
			}
			return strings.ToLower(out[i].In) < strings.ToLower(out[j].In)
		})
	}
	writeJSON(w, map[string]any{"dir": dir, "recorded": out})
}

// oneRecorded answers about one instrument recorded here: its notes, or
// with a key the sound of one of them.
//
// The sound is the recording itself — 16-bit, mono, little-endian, at the
// rate the X-Gscore-Rate header says — which is what the page plays to let
// somebody hear a note before deciding whether to play it again.
func (a *App) oneRecorded(w http.ResponseWriter, r *http.Request, path string) {
	if !a.local || a.inBrowser {
		http.Error(w, "only on this machine", http.StatusForbidden)
		return
	}
	all, err := recordedInstruments(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	in, err := recordedInstrument(path, r.URL.Query().Get("instrument"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if k := r.URL.Query().Get("key"); k != "" {
		key, _ := strconv.Atoi(k)
		for _, tk := range in.Takes {
			if tk.Key != key {
				continue
			}
			raw := make([]byte, 2*len(tk.Data))
			for i, v := range tk.Data {
				binary.LittleEndian.PutUint16(raw[2*i:], uint16(v))
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("X-Gscore-Rate", strconv.Itoa(tk.Rate))
			w.Write(raw)
			return
		}
		http.Error(w, "that instrument has no recording of "+keyName(key),
			http.StatusNotFound)
		return
	}
	infos := make([]takeInfo, 0, len(in.Takes))
	for _, tk := range in.Takes {
		infos = append(infos, infoOfTake(tk))
	}
	writeJSON(w, struct {
		recordedEntry
		Takes []takeInfo `json:"takes"`
	}{entryOf(path, in, len(all) == 1), infos})
}

// madeFileName is a name somebody typed, as a file can be called.
//
// Everything they typed but what a filesystem will not have: the letters of
// their own language stay, because "Ma flûte" kept as "Ma fl-te" is a name
// nobody chose. See safeFileName, which is stricter and is for names that
// come off the network.
func madeFileName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r < 0x20 || r == 0x7f, strings.ContainsRune(`/\:*?"<>|`, r):
			b.WriteByte('-')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Trim(strings.TrimSpace(b.String()), ".")
	if out == "" {
		return "My instrument"
	}
	return out
}

// freeSoundfontPath is where a soundfont of this name goes in a folder: a
// name nothing there has yet.
//
// Never over another one. A soundfont of this name already in the folder is
// an evening somebody spent in front of a microphone, and the notes that
// made it are not kept anywhere else: the new one is numbered and both are
// there to choose between.
func freeSoundfontPath(dir, name string) string {
	base := madeFileName(name)
	path := filepath.Join(dir, base+".sf2")
	for n := 2; fileExists(path); n++ {
		path = filepath.Join(dir, fmt.Sprintf("%s %d.sf2", base, n))
	}
	return path
}

// keepMadeSoundfont writes a soundfont where it is to go.
func keepMadeSoundfont(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Under another name until it is whole, so that a write that stops
	// halfway is never taken for a soundfont.
	tmp, err := os.CreateTemp(dir, "made-*.part")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}
