package main

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxRows           = 64
	maxRowBytes       = 480
	firstTranscriptID = 1000
	maxHistory        = 32
)

type transcriptRow struct {
	id     uint32
	text   string
	marker bool
}
type transcript struct {
	ring        [maxRows]transcriptRow
	start, size int
	serial      uint32
	line        [maxRowBytes]byte
	used        int
	pending     [utf8.UTFMax]byte
	pendingLen  int
}

func (b *transcript) currentID() uint32 { return b.serial + firstTranscriptID }
func (b *transcript) finish() {
	if b.used == 0 {
		return
	}
	b.push(string(b.line[:b.used]), false)
	b.used = 0
}

func (b *transcript) push(text string, marker bool) {
	r := transcriptRow{b.currentID(), text, marker}
	b.ring[(b.start+b.size)%maxRows] = r
	if b.size == maxRows {
		b.start = (b.start + 1) % maxRows
	} else {
		b.size++
	}
	b.serial++
}

func (b *transcript) markCommand(command string) {
	// A send does not share a row with an unfinished server prompt.
	// Let any partial UTF-8 rune finish with the next wire text, not the marker.
	b.finish()
	var label strings.Builder
	label.WriteString("Sent: ")
	for _, r := range command {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
			r = ' '
		}
		if label.Len()+utf8.RuneLen(r) > maxRowBytes {
			break
		}
		label.WriteRune(r)
	}
	b.push(label.String(), true)
}
func (b *transcript) appendRune(r rune) {
	if r == '\n' {
		b.finish()
		return
	}
	if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
		return
	}
	if r == '\u2028' || r == '\u2029' {
		b.finish()
		return
	}
	if b.used+utf8.RuneLen(r) > len(b.line) {
		b.finish()
	}
	b.used += utf8.EncodeRune(b.line[b.used:], r)
}
func (b *transcript) add(text string) {
	for i := 0; i < len(text); i++ {
		b.pending[b.pendingLen] = text[i]
		b.pendingLen++
		for utf8.FullRune(b.pending[:b.pendingLen]) {
			r, n := utf8.DecodeRune(b.pending[:b.pendingLen])
			b.appendRune(r)
			b.pendingLen = copy(b.pending[:], b.pending[n:b.pendingLen])
		}
	}
}
func (b *transcript) rows() []transcriptRow {
	drop := 0
	if b.used > 0 && b.size == maxRows {
		drop = 1
	}
	rows := make([]transcriptRow, 0, b.size+1-drop)
	for i := drop; i < b.size; i++ {
		rows = append(rows, b.ring[(b.start+i)%maxRows])
	}
	if b.used > 0 {
		rows = append(rows, transcriptRow{id: b.currentID(), text: string(b.line[:b.used])})
	}
	return rows
}

type history struct {
	commands []string
	offset   int
}

func (h *history) remember(command string, credential bool) {
	if credential {
		return
	}
	h.offset = 0
	if command == "" {
		return
	}
	if len(h.commands) > 0 && h.commands[len(h.commands)-1] == command {
		return
	}
	if len(h.commands) == maxHistory {
		copy(h.commands, h.commands[1:])
		h.commands = h.commands[:maxHistory-1]
	}
	h.commands = append(h.commands, command)
}
func (h *history) previous() string {
	if h.offset < len(h.commands) {
		h.offset++
	}
	return h.current()
}
func (h *history) next() string {
	if h.offset > 0 {
		h.offset--
	}
	return h.current()
}
func (h *history) current() string {
	if h.offset == 0 {
		return ""
	}
	return h.commands[len(h.commands)-h.offset]
}
