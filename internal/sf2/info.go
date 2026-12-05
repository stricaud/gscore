/*
 * info.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package sf2

import (
	"encoding/binary"
	"errors"
	"io"
	"strings"
)

// Info is what a soundfont says about itself, before any of its sound.
type Info struct {
	// Name is what the bank is called, By whose it is, Comment anything
	// said about it, and Software what wrote the file.
	Name, By, Comment, Software string
}

// infoMost is the most of an INFO list that is read. One is a few hundred
// bytes; a file that claims a larger one is not believed past this.
const infoMost = 1 << 20

// ReadInfo reads what a soundfont says about itself and none of the rest.
//
// The INFO list is the first thing in the file and the recordings come
// after it, so this is a few hundred bytes off the front of a file that may
// be two hundred megabytes: cheap enough to ask of every soundfont in a
// folder, which opening them is not.
func ReadInfo(r io.Reader) (Info, error) {
	var head [12]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return Info{}, errors.New("sf2: too short to be a soundfont")
	}
	if string(head[0:4]) != "RIFF" || string(head[8:12]) != "sfbk" {
		return Info{}, errors.New("sf2: not a soundfont")
	}
	var list [12]byte
	if _, err := io.ReadFull(r, list[:]); err != nil {
		return Info{}, errors.New("sf2: the soundfont stops before it says what it is")
	}
	if string(list[0:4]) != "LIST" || string(list[8:12]) != "INFO" {
		return Info{}, errors.New("sf2: the soundfont does not begin by saying what it is")
	}
	size := int(binary.LittleEndian.Uint32(list[4:8])) - 4
	if size < 0 || size > infoMost {
		return Info{}, errors.New("sf2: what the soundfont says about itself is not a size it could be")
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(r, body); err != nil {
		return Info{}, errors.New("sf2: the soundfont stops in the middle of saying what it is")
	}

	var out Info
	for len(body) >= 8 {
		id := string(body[0:4])
		n := int(binary.LittleEndian.Uint32(body[4:8]))
		body = body[8:]
		if n > len(body) {
			break
		}
		text := body[:n]
		// Text ends at its first zero; what is after it is padding.
		if at := strings.IndexByte(string(text), 0); at >= 0 {
			text = text[:at]
		}
		switch id {
		case "INAM":
			out.Name = string(text)
		case "IENG":
			out.By = string(text)
		case "ICMT":
			out.Comment = string(text)
		case "ISFT":
			out.Software = string(text)
		}
		// Padded to an even length, and the padding not counted.
		n += n % 2
		if n > len(body) {
			break
		}
		body = body[n:]
	}
	return out, nil
}
