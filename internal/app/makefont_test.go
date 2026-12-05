//go:build !js

/*
 * makefont_test.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Making a soundfont out of notes somebody recorded.
 *
 * The notes are sent as they were heard, each is read as it was read when
 * it was shown to whoever played it, and what comes back is a soundfont in
 * the folder the others are in: one the synthesiser opens, with every key
 * of the keyboard played from the recording nearest it.
 */

package app

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	takes "github.com/stricaud/gscore/internal/recording"
	"github.com/stricaud/gscore/internal/synth"
)

// sent frames takes the way the page does: a rate, a count, the samples.
func sent(rate int, each ...[]byte) []byte {
	var out []byte
	for _, one := range each {
		var head [8]byte
		binary.LittleEndian.PutUint32(head[:], uint32(rate))
		binary.LittleEndian.PutUint32(head[4:], uint32(len(one)/2))
		out = append(out, head[:]...)
		out = append(out, one...)
	}
	return out
}

// inFolder has soundfonts kept in a folder of the test's own for as long as
// it runs, and not among whoever is running it's own.
func inFolder(t *testing.T) string {
	t.Helper()
	ScoresDir()
	was := scoresDirOnce.path
	dir := t.TempDir()
	scoresDirOnce.path = dir
	t.Cleanup(func() { scoresDirOnce.path = was })
	return filepath.Join(dir, "soundfonts")
}

// makeFont posts recordings to be made into a soundfont, to a gscore that is
// running on the machine it is asked from.
func makeFont(t *testing.T, h *harness, name string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	h.app.local = true
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost,
		"/api/soundfont/make?name="+url.QueryEscape(name), bytes.NewReader(body))
	h.mux.ServeHTTP(rec, req)
	return rec
}

func TestRecordedNotesAreMadeIntoASoundfont(t *testing.T) {
	dir := inFolder(t)
	h := newHarness(t)

	// Three notes of a flute: G4, C5 and the A between them out of order,
	// which is how somebody who went back for one would send them.
	body := sent(44100,
		blown(392.00, 44100, 1.5), blown(523.25, 44100, 1.5), blown(440, 44100, 1.5))
	rec := makeFont(t, h, "My flute", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("answered %d: %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Font    installed  `json:"font"`
		Notes   []madeNote `json:"notes"`
		LeftOut int        `json:"leftOut"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "My flute.sf2")
	if got.Font.Path != want || got.Font.Name != "My flute" {
		t.Errorf("it was kept as %q, called %q; want %q", got.Font.Path, got.Font.Name, want)
	}

	// Every key from the bottom to the top, each from the note nearest it.
	var said []string
	for _, n := range got.Notes {
		said = append(said, n.Name)
	}
	if strings.Join(said, " ") != "G4 A4 C5" {
		t.Fatalf("the notes are %v, want G4 A4 C5", said)
	}
	if got.Notes[0].Lo != 0 || got.Notes[2].Hi != 127 {
		t.Errorf("the keyboard runs %d to %d, want all of it",
			got.Notes[0].Lo, got.Notes[2].Hi)
	}
	for i := 1; i < len(got.Notes); i++ {
		if got.Notes[i].Lo != got.Notes[i-1].Hi+1 {
			t.Errorf("%s stops at %d and %s starts at %d", got.Notes[i-1].Name,
				got.Notes[i-1].Hi, got.Notes[i].Name, got.Notes[i].Lo)
		}
	}
	// G4 is 67 and A4 is 69: the key between them goes to the lower.
	if got.Notes[0].Hi != 68 || got.Notes[1].Hi != 70 {
		t.Errorf("the keyboard is cut at %d and %d, want 68 and 70",
			got.Notes[0].Hi, got.Notes[1].Hi)
	}
	if got.LeftOut != 0 {
		t.Errorf("%d recordings were left out of three good ones", got.LeftOut)
	}

	// What is on the disk is a soundfont, and it is in the list.
	f, err := synth.LoadFont(want)
	if err != nil {
		t.Fatalf("what was kept cannot be opened: %v", err)
	}
	if f.Name != "My flute" {
		t.Errorf("inside, it is called %q", f.Name)
	}
	if p, _ := f.Lookup(73, false); p.Name != "My flute" {
		t.Errorf("a flute staff would be played through %q", p.Name)
	}
	found := false
	for _, e := range listSoundfonts() {
		found = found || e.Path == want
	}
	if !found {
		t.Error("the new soundfont is not among the ones offered")
	}
}

func TestASoundfontIsNeverMadeOverAnother(t *testing.T) {
	dir := inFolder(t)
	h := newHarness(t)
	body := sent(48000, blown(440, 48000, 1.2))

	first := makeFont(t, h, "Oboe", body)
	second := makeFont(t, h, "Oboe", body)
	if first.Code != http.StatusOK || second.Code != http.StatusOK {
		t.Fatalf("answered %d and %d", first.Code, second.Code)
	}
	for _, name := range []string{"Oboe.sf2", "Oboe 2.sf2"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s is not there: %v", name, err)
		}
	}
	// And nothing left lying about from the writing of them.
	entries, _ := os.ReadDir(dir)
	if len(entries) != 2 {
		t.Errorf("the folder holds %d things, want the two soundfonts", len(entries))
	}
	// The second is called what its file is called, inside as well, so that
	// every list tells the two apart.
	f, err := synth.LoadFont(filepath.Join(dir, "Oboe 2.sf2"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "Oboe 2" {
		t.Errorf("the second one calls itself %q", f.Name)
	}
}

func TestASoundfontKeepsTheNameItWasGiven(t *testing.T) {
	for typed, want := range map[string]string{
		"Ma flûte":        "Ma flûte",
		"Bb/A clarinet":   "Bb-A clarinet",
		"  ..  ":          "My instrument",
		"../../elsewhere": "-..-elsewhere",
	} {
		if got := madeFileName(typed); got != want {
			t.Errorf("%q is kept as %q, want %q", typed, got, want)
		}
	}
	dir := inFolder(t)
	h := newHarness(t)
	rec := makeFont(t, h, "Ma flûte", sent(44100, blown(440, 44100, 1.2)))
	if rec.Code != http.StatusOK {
		t.Fatalf("answered %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "Ma flûte.sf2")); err != nil {
		t.Errorf("it is not there under its own name: %v", err)
	}
}

func TestASoundThatIsNotANoteIsLeftOutAndSaid(t *testing.T) {
	inFolder(t)
	h := newHarness(t)

	// A note and a second of nothing at all.
	quiet := make([]byte, 2*44100)
	rec := makeFont(t, h, "Mixed", sent(44100, blown(440, 44100, 1.5), quiet))
	if rec.Code != http.StatusOK {
		t.Fatalf("answered %d: %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Notes   []madeNote `json:"notes"`
		LeftOut int        `json:"leftOut"`
	}
	json.Unmarshal(rec.Body.Bytes(), &got)
	if len(got.Notes) != 1 || got.LeftOut != 1 {
		t.Errorf("%d notes kept and %d left out, want one of each",
			len(got.Notes), got.LeftOut)
	}

	// Nothing but silence: there is no instrument to make, in words.
	none := makeFont(t, h, "Nothing", sent(44100, quiet))
	if none.Code != http.StatusBadRequest ||
		!strings.Contains(none.Body.String(), "no note could be heard") {
		t.Errorf("silence answered %d: %s", none.Code, none.Body.String())
	}
	// And a body cut off halfway is refused, not half read.
	whole := sent(44100, blown(440, 44100, 1.5))
	cut := makeFont(t, h, "Cut", whole[:len(whole)/2])
	if cut.Code != http.StatusBadRequest {
		t.Errorf("half a recording answered %d", cut.Code)
	}
}

func TestTheLaterOfTwoTakesOfANoteIsTheOneKept(t *testing.T) {
	a := takes.Take{Data: make([]int16, 100), Rate: 44100, Hz: 440, Key: 69, Cents: -20}
	b := takes.Take{Data: make([]int16, 200), Rate: 44100, Hz: 441, Key: 69, Cents: 4}
	inst, left, err := instrumentOfTakes("Twice", "", []takes.Take{a, b})
	if err != nil {
		t.Fatal(err)
	}
	font, err := fontOfInstruments("Twice", []madeInstrument{inst})
	if err != nil {
		t.Fatal(err)
	}
	notes := inst.laidOut()
	if len(notes) != 1 || left != 0 || len(font.Samples) != 1 {
		t.Fatalf("%d notes, %d left out, %d samples", len(notes), left, len(font.Samples))
	}
	if font.Samples[0].Cents != 4 || len(font.Samples[0].Data) != 200 {
		t.Error("the first take was kept and the second thrown away")
	}
	if notes[0].Lo != 0 || notes[0].Hi != 127 {
		t.Errorf("one note covers %d to %d, want the whole keyboard", notes[0].Lo, notes[0].Hi)
	}
}

func TestThePageIsHandedTheFileWhereThereIsNoDisk(t *testing.T) {
	dir := inFolder(t)
	h := newHarness(t)
	h.app.local = true
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/soundfont/make?name=Page&as=file",
		bytes.NewReader(sent(44100, blown(440, 44100, 1.5))))
	h.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("answered %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := synth.LoadFontFrom(bytes.NewReader(rec.Body.Bytes()), "Page"); err != nil {
		t.Errorf("what came back is not a soundfont: %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("and %d files were written all the same", len(entries))
	}
}

// Over a network there is no making one: it is a file on somebody's disk.
func TestASoundfontIsMadeOnlyOnTheMachineItIsKeptOn(t *testing.T) {
	dir := inFolder(t)
	h := newHarness(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/soundfont/make?name=Far",
		bytes.NewReader(sent(44100, blown(440, 44100, 1.5))))
	h.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("answered %d: %s", rec.Code, rec.Body.String())
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("and %d files were written all the same", len(entries))
	}
}

// madeHere asks which instruments have been recorded.
func madeHere(t *testing.T, h *harness) []recordedEntry {
	t.Helper()
	rec := httptest.NewRecorder()
	h.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/soundfont/made", nil))
	var got struct {
		Recorded []recordedEntry `json:"recorded"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("%s: %v", rec.Body.String(), err)
	}
	return got.Recorded
}

func TestTheInstrumentsAlreadyRecordedAreListedWithTheirNotes(t *testing.T) {
	dir := inFolder(t)
	h := newHarness(t)
	makeFont(t, h, "Oboe", sent(44100, blown(440, 44100, 1.2)))
	makeFont(t, h, "Flute", sent(44100,
		blown(392, 44100, 1.2), blown(523.25, 44100, 1.2)))
	// And one that was downloaded, which is nobody's recording.
	if err := os.WriteFile(filepath.Join(dir, "General.sf2"), []byte("RIFF....sfbk"), 0o644); err != nil {
		t.Fatal(err)
	}

	var said []string
	for _, f := range madeHere(t, h) {
		said = append(said, f.Name+": "+strings.Join(f.Notes, " "))
	}
	if got := strings.Join(said, " | "); got != "Flute: G4 C5 | Oboe: A4" {
		t.Errorf("the instruments recorded are %q", got)
	}
}

func TestAnInstrumentIsReplacedOnlyWhenThatIsAskedFor(t *testing.T) {
	dir := inFolder(t)
	h := newHarness(t)
	first := sent(44100, blown(440, 44100, 1.2))
	second := sent(44100, blown(392, 44100, 1.2), blown(523.25, 44100, 1.2))
	post := func(query string, body []byte) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost,
			"/api/soundfont/make?name=Oboe"+query, bytes.NewReader(body)))
		return rec
	}
	makeFont(t, h, "Oboe", first)
	path := filepath.Join(dir, "Oboe.sf2")
	// Read once, as playing through it would have, so that there is
	// something remembered about the old one to be wrong about.
	if _, err := loadFont(path); err != nil {
		t.Fatal(err)
	}
	was, _ := os.ReadFile(path)

	// Asked to ask: told what is there, and nothing touched.
	asked := post("&exists=ask", second)
	if asked.Code != http.StatusConflict {
		t.Fatalf("answered %d: %s", asked.Code, asked.Body.String())
	}
	var clash struct {
		Exists, Recorded bool
		Name             string
		Holds            []string
	}
	if err := json.Unmarshal(asked.Body.Bytes(), &clash); err != nil {
		t.Fatal(err)
	}
	if !clash.Exists || !clash.Recorded || clash.Name != "Oboe" ||
		strings.Join(clash.Holds, "; ") != "Oboe: A4" {
		t.Errorf("what is there was said to be %+v", clash)
	}
	now, _ := os.ReadFile(path)
	if !bytes.Equal(was, now) {
		t.Fatal("asking wrote over it")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("asking left %d files, want the one", len(entries))
	}

	// Told to: the new one is where the old one was, and is what plays.
	if rec := post("&exists=replace", second); rec.Code != http.StatusOK {
		t.Fatalf("answered %d: %s", rec.Code, rec.Body.String())
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("replacing left %d files, want the one", len(entries))
	}
	if in, _ := recordedInstrument(path, ""); strings.Join(in.noteNames(), " ") != "G4 C5" {
		t.Errorf("after replacing it holds %v", in.noteNames())
	}
	f, err := loadFont(path)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); f == nil || bytes.Equal(b, was) {
		t.Error("the old one is still what is there")
	}
	fresh, _ := synth.LoadFont(path)
	if fresh == nil || len(f.Presets()) != len(fresh.Presets()) {
		t.Error("the one remembered is not the one on the disk")
	}

	// And where nothing of the name is there, asking is no obstacle.
	if rec := post("2&exists=ask", first); rec.Code != http.StatusOK {
		t.Errorf("a new name answered %d: %s", rec.Code, rec.Body.String())
	}
}

// get asks about one recorded instrument.
func getMade(h *harness, query string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/soundfont/made?"+query, nil))
	return rec
}

func TestTheNotesOfARecordedInstrumentCanBeLookedAtAndHeard(t *testing.T) {
	dir := inFolder(t)
	h := newHarness(t)
	makeFont(t, h, "Flute", sent(44100,
		blown(392, 44100, 1.5), blown(523.25, 44100, 1.5)))
	path := filepath.Join(dir, "Flute.sf2")
	font := "font=" + url.QueryEscape(path)

	rec := getMade(h, font)
	if rec.Code != http.StatusOK {
		t.Fatalf("answered %d: %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Name  string
		Takes []takeInfo
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Name != "Flute" || len(got.Takes) != 2 ||
		got.Takes[0].Name != "G4" || got.Takes[1].Name != "C5" {
		t.Fatalf("it is %q holding %+v", got.Name, got.Takes)
	}
	for _, tk := range got.Takes {
		if tk.Seconds < 1 || tk.Seconds > 2 || tk.LoopEnd <= tk.LoopStart || tk.Peak < 0.2 {
			t.Errorf("%s came back as %+v", tk.Name, tk)
		}
	}

	// One of them, to be played: the recording, and the rate it is at.
	sound := getMade(h, font+"&key=67")
	if sound.Code != http.StatusOK || sound.Header().Get("X-Gscore-Rate") != "44100" {
		t.Fatalf("answered %d at rate %q", sound.Code, sound.Header().Get("X-Gscore-Rate"))
	}
	if n := sound.Body.Len() / 2; n != got.Takes[0].Frames {
		t.Errorf("%d frames to play, and the note is %d long", n, got.Takes[0].Frames)
	}
	if none := getMade(h, font+"&key=60"); none.Code != http.StatusNotFound {
		t.Errorf("a note that was never played answered %d", none.Code)
	}

	// A soundfont that is nobody's recording has no notes to hand over.
	other := filepath.Join(dir, "General.sf2")
	os.WriteFile(other, []byte("RIFF....sfbk"), 0o644)
	if rec := getMade(h, "font="+url.QueryEscape(other)); rec.Code != http.StatusBadRequest {
		t.Errorf("a downloaded soundfont answered %d", rec.Code)
	}
}

func TestANoteIsPlayedAgainIntoAnInstrumentAndTheOthersAreKept(t *testing.T) {
	dir := inFolder(t)
	h := newHarness(t)
	makeFont(t, h, "Flute", sent(44100,
		blown(392, 44100, 1.5), blown(440, 44100, 1.5), blown(523.25, 44100, 1.5)))
	path := filepath.Join(dir, "Flute.sf2")
	notesOf := func() []takes.Take {
		in, err := recordedInstrument(path, "")
		if err != nil {
			t.Fatal(err)
		}
		return in.Takes
	}
	before := notesOf()
	if len(before) != 3 {
		t.Fatalf("%d notes to begin with", len(before))
	}

	// G4 kept, A4 thrown away, C5 played again — longer this time — and a
	// D5 added.
	q := url.Values{"name": {"Flute"}, "into": {path},
		"from": {path}, "keep": {"67,72"}}
	rec := httptest.NewRecorder()
	h.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost,
		"/api/soundfont/make?"+q.Encode(),
		bytes.NewReader(sent(44100, blown(523.25, 44100, 2.5), blown(587.33, 44100, 1.5)))))
	if rec.Code != http.StatusOK {
		t.Fatalf("answered %d: %s", rec.Code, rec.Body.String())
	}
	after := notesOf()
	var said []string
	for _, tk := range after {
		said = append(said, keyName(tk.Key))
	}
	if strings.Join(said, " ") != "G4 C5 D5" {
		t.Fatalf("it now holds %v, want G4 C5 D5", said)
	}
	// The note that was kept is the recording it was, to the sample, with
	// the loop it had: carried over, and not read a second time.
	g := after[0]
	if len(g.Data) != len(before[0].Data) || g.LoopStart != before[0].LoopStart ||
		g.LoopEnd != before[0].LoopEnd || g.Cents != before[0].Cents {
		t.Error("the note that was kept is not the note that was there")
	}
	for i := range g.Data {
		if g.Data[i] != before[0].Data[i] {
			t.Fatalf("the note that was kept differs at frame %d", i)
		}
	}
	// And the one played again is the new one.
	if len(after[1].Data) <= len(before[2].Data) {
		t.Error("C5 is still the first recording of it")
	}

	// Nothing new at all: a note taken away and the rest saved.
	q.Set("keep", "67")
	rec = httptest.NewRecorder()
	h.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost,
		"/api/soundfont/make?"+q.Encode(), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("answered %d: %s", rec.Code, rec.Body.String())
	}
	if left := notesOf(); len(left) != 1 || left[0].Key != 67 {
		t.Errorf("after taking the others away it holds %d notes", len(left))
	}
}

// combine asks for instruments already recorded to be put in one soundfont.
func combine(h *harness, name, exists string, picks ...[2]string) *httptest.ResponseRecorder {
	h.app.local = true
	type pick struct {
		Font string `json:"font"`
		Name string `json:"name"`
	}
	var body struct {
		Instruments []pick `json:"instruments"`
	}
	for _, p := range picks {
		body.Instruments = append(body.Instruments, pick{p[0], p[1]})
	}
	raw, _ := json.Marshal(body)
	q := url.Values{"name": {name}}
	if exists != "" {
		q.Set("exists", exists)
	}
	rec := httptest.NewRecorder()
	h.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost,
		"/api/soundfont/combine?"+q.Encode(), bytes.NewReader(raw)))
	return rec
}

// sayFont posts recordings to be made into an instrument that says what it is.
func sayFont(t *testing.T, h *harness, name, sound string, body []byte) {
	t.Helper()
	h.app.local = true
	q := url.Values{"name": {name}, "sound": {sound}}
	rec := httptest.NewRecorder()
	h.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost,
		"/api/soundfont/make?"+q.Encode(), bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("answered %d: %s", rec.Code, rec.Body.String())
	}
}

func TestInstrumentsAreCombinedIntoOneSoundfont(t *testing.T) {
	dir := inFolder(t)
	h := newHarness(t)
	sayFont(t, h, "Silver", "wind.flutes.flute", sent(44100,
		blown(392, 44100, 1.5), blown(523.25, 44100, 1.5)))
	sayFont(t, h, "Cornet", "brass.trumpet", sent(48000, blown(440, 48000, 1.5)))
	// One whose name says what it is, and one that says nothing.
	makeFont(t, h, "Ma flûte", sent(44100, blown(587.33, 44100, 1.5)))
	makeFont(t, h, "Thing", sent(44100, blown(330, 44100, 1.5)))
	at := func(name string) string { return filepath.Join(dir, name+".sf2") }
	silver, _ := recordedInstrument(at("Silver"), "")

	rec := combine(h, "My band", "ask",
		[2]string{at("Silver"), ""}, [2]string{at("Cornet"), "Cornet"},
		[2]string{at("Ma flûte"), ""}, [2]string{at("Thing"), ""})
	if rec.Code != http.StatusOK {
		t.Fatalf("answered %d: %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Font        installed
		Instruments int
		Unfound     []string
	}
	json.Unmarshal(rec.Body.Bytes(), &got)
	if got.Font.Path != at("My band") || got.Instruments != 4 {
		t.Fatalf("made %q with %d instruments", got.Font.Path, got.Instruments)
	}
	// The second flute is not where a flute staff looks, and the thing
	// that says nothing is nowhere a staff looks: both are said.
	if strings.Join(got.Unfound, ", ") != "Ma flûte, Thing" {
		t.Errorf("the ones no staff will find are said to be %v", got.Unfound)
	}

	// The file holds the four, each as it was: named, of its kind, with
	// its own notes, to the sample.
	in, err := recordedInstruments(at("My band"))
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, one := range in {
		said = append(said, one.Name+" ("+one.Sound+") "+strings.Join(one.noteNames(), " "))
	}
	want := "Silver (wind.flutes.flute) G4 C5 | Cornet (brass.trumpet) A4 | " +
		"Ma flûte (wind.flutes.flute) D5 | Thing () E4"
	if strings.Join(said, " | ") != want {
		t.Fatalf("it holds\n  %s\nwant\n  %s", strings.Join(said, " | "), want)
	}
	for i, tk := range in[0].Takes {
		was := silver.Takes[i]
		if len(tk.Data) != len(was.Data) || tk.LoopStart != was.LoopStart ||
			tk.LoopEnd != was.LoopEnd || tk.Rate != was.Rate {
			t.Fatalf("%s of the flute is not the recording it was", keyName(tk.Key))
		}
		for j := range tk.Data {
			if tk.Data[j] != was.Data[j] {
				t.Fatalf("%s of the flute differs at frame %d", keyName(tk.Key), j)
			}
		}
	}
	// The trumpet was recorded at another rate, and still is.
	if in[1].Takes[0].Rate != 48000 {
		t.Errorf("the trumpet is now at %d", in[1].Takes[0].Rate)
	}

	// A staff is played by the one it is scored for: a flute by the first
	// flute, a trumpet by the trumpet, and anything else by the lowest in
	// the file, which is how a soundfont without the instrument answers —
	// and that is one of those that said what they are, not the thing that
	// did not.
	f, err := synth.LoadFont(at("My band"))
	if err != nil {
		t.Fatal(err)
	}
	for program, want := range map[int]string{73: "Silver", 56: "Cornet", 40: "Cornet", 0: "Cornet"} {
		if p, _ := f.Lookup(program, false); p.Name != want {
			t.Errorf("program %d is played by %q, want %q", program, p.Name, want)
		}
	}

	// The ones it was made of are still there, and all are listed: the
	// instruments by themselves first, then the soundfont that gathers them.
	var listed []string
	for _, e := range madeHere(t, h) {
		where := ""
		if !e.Alone {
			where = " in " + e.In
		}
		listed = append(listed, e.Name+where)
	}
	if got := strings.Join(listed, ", "); got != "Cornet, Ma flûte, Silver, Thing, "+
		"Silver in My band, Cornet in My band, Ma flûte in My band, Thing in My band" {
		t.Errorf("listed: %s", got)
	}

	// The name is taken now: asked, it says what is there and makes nothing.
	again := combine(h, "My band", "ask", [2]string{at("Silver"), ""}, [2]string{at("Cornet"), ""})
	if again.Code != http.StatusConflict ||
		!strings.Contains(again.Body.String(), "Cornet: A4") {
		t.Errorf("a name that is taken answered %d: %s", again.Code, again.Body.String())
	}
	if one := combine(h, "Alone", "", [2]string{at("Silver"), ""}); one.Code != http.StatusBadRequest {
		t.Errorf("combining one instrument answered %d", one.Code)
	}
}

func TestAnInstrumentInsideASoundfontOfSeveralIsHeardAndPlayedAgain(t *testing.T) {
	dir := inFolder(t)
	h := newHarness(t)
	sayFont(t, h, "Flute", "wind.flutes.flute", sent(44100,
		blown(392, 44100, 1.5), blown(523.25, 44100, 1.5)))
	sayFont(t, h, "Cornet", "brass.trumpet", sent(44100, blown(440, 44100, 1.5)))
	at := func(name string) string { return filepath.Join(dir, name+".sf2") }
	if rec := combine(h, "Band", "", [2]string{at("Flute"), ""}, [2]string{at("Cornet"), ""}); rec.Code != http.StatusOK {
		t.Fatalf("answered %d: %s", rec.Code, rec.Body.String())
	}
	band := at("Band")
	before, _ := recordedInstruments(band)

	// The trumpet in it, asked about by name: its one note, and the sound.
	q := url.Values{"font": {band}, "instrument": {"Cornet"}}
	rec := getMade(h, q.Encode())
	var got struct {
		recordedEntry
		Takes []takeInfo
	}
	json.Unmarshal(rec.Body.Bytes(), &got)
	if got.Name != "Cornet" || got.In != "Band" || got.Alone || got.Is == "" ||
		len(got.Takes) != 1 || got.Takes[0].Name != "A4" {
		t.Fatalf("answered %d: %s", rec.Code, rec.Body.String())
	}
	q.Set("key", "69")
	if sound := getMade(h, q.Encode()); sound.Code != http.StatusOK ||
		sound.Body.Len()/2 != got.Takes[0].Frames {
		t.Errorf("its A4 answered %d with %d frames", sound.Code, sound.Body.Len()/2)
	}

	// A note added to it and saved back where it was: the flute beside it
	// is not touched, and nothing new is in the folder.
	save := url.Values{"name": {"Cornet"}, "into": {band}, "from": {band},
		"instrument": {"Cornet"}, "keep": {"69"}, "sound": {"brass.trumpet"}}
	out := httptest.NewRecorder()
	h.mux.ServeHTTP(out, httptest.NewRequest(http.MethodPost,
		"/api/soundfont/make?"+save.Encode(),
		bytes.NewReader(sent(44100, blown(587.33, 44100, 1.5)))))
	if out.Code != http.StatusOK {
		t.Fatalf("answered %d: %s", out.Code, out.Body.String())
	}
	after, err := recordedInstruments(band)
	if err != nil || len(after) != 2 {
		t.Fatalf("%d instruments afterwards: %v", len(after), err)
	}
	if after[0].Name != "Flute" || after[1].Name != "Cornet" ||
		strings.Join(after[1].noteNames(), " ") != "A4 D5" {
		t.Errorf("it now holds %s %v and %s %v", after[0].Name, after[0].noteNames(),
			after[1].Name, after[1].noteNames())
	}
	if len(after[0].Takes) != len(before[0].Takes) ||
		len(after[0].Takes[0].Data) != len(before[0].Takes[0].Data) {
		t.Error("the flute beside it was changed")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 3 {
		t.Errorf("the folder holds %d files, want the three", len(entries))
	}
}

func TestEachInstrumentIsFiledWhereAStaffWillLookForIt(t *testing.T) {
	in := func(sound string) madeInstrument { return madeInstrument{Sound: sound} }
	got := placesFor([]madeInstrument{
		in(""), in("wind.flutes.flute"), in("wind.flutes.flute"), in("keyboard.piano"), in(""),
	})
	want := []presetPlace{{0, 127}, {0, 73}, {1, 73}, {0, 0}, {0, 126}}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("instrument %d is at bank %d program %d, want %d and %d",
				i+1, got[i].bank, got[i].program, want[i].bank, want[i].program)
		}
	}
	// Alone in its file it needs no finding, and is where one of one
	// instrument always is.
	if alone := placesFor([]madeInstrument{in("")}); alone[0] != (presetPlace{0, 0}) {
		t.Errorf("alone and saying nothing it is at %+v", alone[0])
	}
	// What a recording is of: what was said, or what its name says.
	for _, c := range [][3]string{
		{"brass.trumpet", "Anything", "brass.trumpet"},
		{"", "Ma flûte", "wind.flutes.flute"},
		{"no.such.thing", "Thing", ""},
		{"", "", ""},
	} {
		if got := saidSound(c[0], c[1]); got != c[2] {
			t.Errorf("%q called %q is taken for %q, want %q", c[0], c[1], got, c[2])
		}
	}
}
