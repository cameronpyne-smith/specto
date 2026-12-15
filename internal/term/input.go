package term

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

type Kind int

const (
	Rune Kind = iota
	Ctrl
	Enter
	Escape
	Tab
	Backspace
	Up
	Down
	Left
	Right
	PageUp
	PageDown
	Home
	End
	WheelUp
	WheelDown
	Report
)

type Event struct {
	Kind   Kind
	Rune   rune
	Report string
}

type Decoder struct {
	pending []byte
}

const maxSequence = 4096

func (d *Decoder) Pending() bool {
	return len(d.pending) > 0
}

func (d *Decoder) Feed(data []byte) []Event {
	d.pending = append(d.pending, data...)
	var events []Event
	for len(d.pending) > 0 {
		used, event, ok := decode(d.pending)
		if used == 0 {
			if len(d.pending) > maxSequence {
				d.pending = nil
			}
			break
		}
		d.pending = d.pending[used:]
		if ok {
			events = append(events, event)
		}
	}
	return events
}

func (d *Decoder) Flush() []Event {
	var events []Event
	if len(d.pending) == 1 && d.pending[0] == 0x1b {
		events = append(events, Event{Kind: Escape})
	}
	d.pending = nil
	return events
}

func decode(b []byte) (used int, event Event, ok bool) {
	switch c := b[0]; {
	case c == 0x1b:
		return decodeEscape(b)
	case c == '\r' || c == '\n':
		return 1, Event{Kind: Enter}, true
	case c == '\t':
		return 1, Event{Kind: Tab}, true
	case c == 0x7f || c == 0x08:
		return 1, Event{Kind: Backspace}, true
	case c >= 1 && c <= 26:
		return 1, Event{Kind: Ctrl, Rune: rune('a' + c - 1)}, true
	case c < 0x20:
		return 1, Event{}, false
	}
	if !utf8.FullRune(b) {
		if len(b) < utf8.UTFMax {
			return 0, Event{}, false
		}
		return 1, Event{}, false
	}
	r, size := utf8.DecodeRune(b)
	if r == utf8.RuneError {
		return size, Event{}, false
	}
	return size, Event{Kind: Rune, Rune: r}, true
}

func decodeEscape(b []byte) (int, Event, bool) {
	if len(b) < 2 {
		return 0, Event{}, false
	}
	switch b[1] {
	case '[':
		return decodeCSI(b)
	case 'O':
		if len(b) < 3 {
			return 0, Event{}, false
		}
		if kind, known := finals[b[2]]; known {
			return 3, Event{Kind: kind}, true
		}
		return 3, Event{}, false
	case 'P', ']', '_', '^', 'X':
		return skipString(b)
	case 0x1b:
		return 1, Event{Kind: Escape}, true
	}
	return 2, Event{}, false
}

var finals = map[byte]Kind{'A': Up, 'B': Down, 'C': Right, 'D': Left, 'H': Home, 'F': End}

var tildes = map[string]Kind{"1": Home, "7": Home, "4": End, "8": End, "5": PageUp, "6": PageDown}

func decodeCSI(b []byte) (int, Event, bool) {
	end := 2
	for end < len(b) && (b[end] < 0x40 || b[end] > 0x7e) {
		if b[end] < 0x20 || b[end] > 0x3f {
			return end, Event{}, false
		}
		end++
	}
	if end == len(b) {
		return 0, Event{}, false
	}
	final, params := b[end], string(b[2:end])
	used := end + 1
	switch {
	case strings.HasPrefix(params, "<") && (final == 'M' || final == 'm'):
		button, _ := strconv.Atoi(strings.SplitN(params[1:], ";", 2)[0])
		switch {
		case final == 'M' && button&^0x1c == 64:
			return used, Event{Kind: WheelUp}, true
		case final == 'M' && button&^0x1c == 65:
			return used, Event{Kind: WheelDown}, true
		}
		return used, Event{}, false
	case final == '~':
		if kind, known := tildes[strings.SplitN(params, ";", 2)[0]]; known {
			return used, Event{Kind: kind}, true
		}
		return used, Event{}, false
	case final == 't' || final == 'c' || final == 'R':
		return used, Event{Kind: Report, Report: params + string(final)}, true
	}
	if kind, known := finals[final]; known {
		return used, Event{Kind: kind}, true
	}
	return used, Event{}, false
}

func skipString(b []byte) (int, Event, bool) {
	for i := 2; i < len(b); i++ {
		if b[i] == 0x07 {
			return i + 1, Event{}, false
		}
		if b[i] == 0x1b && i+1 < len(b) && b[i+1] == '\\' {
			return i + 2, Event{}, false
		}
	}
	return 0, Event{}, false
}
