package main

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	iac        byte = 255
	will       byte = 251
	wont       byte = 252
	do         byte = 253
	dont       byte = 254
	sb         byte = 250
	se         byte = 240
	optEcho    byte = 1
	optSGA     byte = 3
	optEOR     byte = 25
	maxCommand      = 4096
)

// The parser keeps only protocol state between reads. Neither a subnegotiation
// nor an ANSI control string is buffered, regardless of its length.
type decoder struct {
	telnet, verb, ansi, utfLeft byte
	cr                          bool
	remote, local               [256]bool
}

func (d *decoder) remoteEcho() bool { return d.remote[optEcho] }

func (d *decoder) feed(data []byte) (text, reply []byte) {
	for _, b := range data {
		switch d.telnet {
		case 0:
			if b == iac {
				d.telnet = 1
				continue
			}
		case 1:
			d.telnet = 0
			switch b {
			case iac: // escaped literal byte
			case will, wont, do, dont:
				d.telnet = 2
				d.verb = b
				continue
			case sb:
				d.telnet = 3
				continue
			default:
				continue
			}
		case 2:
			d.telnet = 0
			var answer byte
			switch d.verb {
			case will:
				if b != optEcho && b != optSGA && b != optEOR {
					answer = dont
				} else if !d.remote[b] {
					d.remote[b] = true
					answer = do
				}
			case wont:
				if d.remote[b] {
					d.remote[b] = false
					answer = dont
				}
			case do:
				if b != optSGA {
					answer = wont
				} else if !d.local[b] {
					d.local[b] = true
					answer = will
				}
			case dont:
				if d.local[b] {
					d.local[b] = false
					answer = wont
				}
			}
			if answer != 0 {
				reply = append(reply, iac, answer, b)
			}
			continue
		case 3:
			if b == iac {
				d.telnet = 4
			}
			continue
		case 4:
			d.telnet = 3
			if b == se {
				d.telnet = 0
			}
			continue
		}
		switch d.ansi {
		case 1: // ESC introducer
			switch b {
			case '[':
				d.ansi = 2
			case ']', 'P', 'X', '^', '_':
				d.ansi = 3
			case 0x1b: // restart ESC
			default:
				if b >= 0x20 && b <= 0x2f {
					d.ansi = 5
				} else {
					d.ansi = 0
				}
			}
			continue
		case 2: // CSI parameters/intermediates through the final byte
			if b == 0x1b {
				d.ansi = 1
			} else if (b >= 0x40 && b <= 0x7e) || b == 0x18 || b == 0x1a {
				d.ansi = 0
			}
			continue
		case 3: // OSC, DCS and other terminal strings
			if b == 0x1b {
				d.ansi = 4
			} else if b == 0x07 || b == 0x18 || b == 0x1a {
				d.ansi = 0
			}
			continue
		case 4:
			if b == '\\' || b == 0x07 {
				d.ansi = 0
			} else if b != 0x1b {
				d.ansi = 3
			}
			continue
		case 5: // e.g. ESC ( B
			if b == 0x1b {
				d.ansi = 1
			} else if b >= 0x30 && b <= 0x7e {
				d.ansi = 0
			}
			continue
		}
		if d.utfLeft > 0 && b >= 0x80 && b <= 0xbf {
			d.utfLeft--
			text = append(text, b)
			continue
		}
		d.utfLeft = 0
		switch b {
		case 0x1b:
			d.ansi = 1
			continue
		case 0x9b:
			d.ansi = 2
			continue
		case 0x90, 0x98, 0x9d, 0x9e, 0x9f:
			d.ansi = 3
			continue
		}
		if d.cr {
			d.cr = false
			if b == '\n' || b == 0 {
				continue
			}
		}
		switch {
		case b == '\r':
			text = append(text, '\n')
			d.cr = true
		case b == '\n':
			text = append(text, b)
		case b == '\t':
			text = append(text, ' ', ' ', ' ', ' ')
		case b >= 32 && b < 127:
			text = append(text, b)
		case b == iac: // literal IAC is not valid UTF-8
			text = append(text, '?')
		case b >= 0xc2 && b <= 0xf4:
			text = append(text, b)
			switch {
			case b < 0xe0:
				d.utfLeft = 1
			case b < 0xf0:
				d.utfLeft = 2
			default:
				d.utfLeft = 3
			}
		}
	}
	return text, reply
}

func frameCommand(s string) ([]byte, error) {
	if len(s) > maxCommand || !utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl) {
		return nil, errors.New("Use a single command of up to 4096 UTF-8 bytes, without control characters")
	}
	return append([]byte(s), '\r', '\n'), nil
}
