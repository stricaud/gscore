# How gscore is put together

For anybody changing it: where things are, the one rule that keeps them
apart, and what the 2026 rewrite changed from the C program and why.

## Where it came from

gscore was written in C and GTK+ between 2001 and 2005, and released up to
0.0.9 "harder, better, stronger, faster" in April 2005. It was a
*non-page-oriented* notation program: no page breaks, no justification, one
unbroken strip of music designed for editing rather than printing. Mandrake and
Mandriva packaged it from December 2004, and OpenMandriva still ships it today.

This tree is the 2026 rewrite. The C version is still in this repository's
history, and the decisions it made are written down in
[the engraving notes](engraving.md).

## The order it was built in

The order it was built in was deliberate and is worth knowing, because it is
why the tests are where they are: the model, the importers and the engraver
were finished as a headless library first, and the window came last. Every
musical decision is therefore testable without a screen, and the interface is
a view of a thing that already worked.

## One interface, hosted two ways

The window is a [`webview`](https://github.com/webview/webview_go) around a
local HTTP server — WebKit on macOS, WebKitGTK on Linux, WebView2 on Windows —
and the *same* interface compiles to WebAssembly and runs with no server at
all. One interface, two ways of hosting it, rather than two interfaces to keep
in step.

```sh
go build ./...
go test ./...
go run . samples/altes-10e-solo.abc          # opens the editor
go run . -o out.pdf samples/the-entertainer.mxl
sh web/build.sh                   # the site, including these documents
```

## Where things are

The one rule: music goes in, geometry comes out, and the two never meet in
the same package. `model` knows no pixels; `engrave` knows no files; `render`
knows no music.

```
main.go              the entry point: a window, a server, or one file in and out

internal/model/      music, with no geometry and no I/O
internal/format/     the import and export registry, one package per format
internal/engrave/    music in, shapes out — the layout, in staff spaces
internal/render/     those shapes as SVG, PDF or a standalone page
internal/app/        the editor: HTTP endpoints, and ui/ is the interface
internal/desktop/    the native window around it
internal/analysis/   reading the music back: keys, range, voice leading
internal/smufl/      the music font and the glyph names
internal/symbol/     hand-drawn marks, for what no font carries
internal/synth/      playback, and internal/midi, internal/flac beside it
internal/flute/      every fingering the instrument has
internal/brand/      Gilbert
internal/pdf/        a PDF writer, and internal/sfnt reads the font for it

web/                 the WebAssembly build and the site generator
docs/                the documentation — user chapters and design decisions
samples/             scores, and an embeddable page to put one in
packaging/           what the installers are built from
assets/history/      a screenshot of gscore 0.0.9, from 2005
testdata/reference/  output the C engine produced in 2004
```

## What changed from the C version, and why

**Go, not C.** 15,000 lines of C with manual memory management and GLib linked
lists throughout. Of that, roughly 5,500 lines carried the music and 6,900 were
GTK2 dialog plumbing.

**No GTK.** Not a preference — a necessity. The UI was built on libglade, which
has been obsolete since 2008 and is unavailable on macOS, and drew through the
`gdk_draw_*` family, which GTK3 removed outright. Reviving the old interface
would have cost more than replacing it.

**No CMake, no autotools, no SCons.** The tree has carried all three over its
life. `go build` now.

**The model holds no geometry.** The 0.0.9 `Object_t` stored six screen
coordinates on every musical object, and `Score_t` held widths, heights and a
window title. Engraving is now a pure function from music to geometry, measured
in staff spaces rather than pixels, which is what lets the same engine serve
screen, print and PDF.

**Real pitches.** `pitch` used to be a staff position. It is now a step, an
octave and an alteration, so that transposition keeps its spelling and what
*sounds* stays separate from what is *printed*.

**Voices.** The old model had none, which is why its own sample file — a
three-voice piece, `V:0` through `V:2` — could not round-trip.

**Compiled-in formats.** The dlopen plugin loader is a registry. Go's `plugin`
package does not work on Windows and demands an identical toolchain where it
does. ABC no longer needs the external libabcp, whose build problems the 0.0.9
release notes had to apologise for.

**A music font.** 287 XPM bitmaps become SMuFL glyphs, with Bravura as the
default. Hand-drawn symbols remain fully supported for everything no font
carries — see [symbols](symbols.md).
