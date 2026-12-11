package gallery

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Key identifies a non-text key press. Printable characters arrive as KeyRune
// with Rune set.
type Key int

const (
	KeyUnknown Key = iota
	KeyRune
	KeyEnter
	KeyBackspace
	KeyDelete
	KeyTab
	KeyShiftTab
	KeyEsc
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyCtrlC
	KeyCtrlD
	KeyCtrlU
	KeyCtrlF
	KeyCtrlB
)

// Event is one parsed key press.
type Event struct {
	Key  Key
	Rune rune
}

// ParseEvents decodes terminal input into key events. A trailing, incomplete
// escape sequence is returned as rest so the caller can prepend the next read.
// A lone ESC byte is treated as the Esc key; terminals normally deliver a full
// arrow-key sequence in one read.
func ParseEvents(data []byte) (events []Event, rest []byte) {
	for i := 0; i < len(data); {
		b := data[i]
		switch {
		case b == 0x1b:
			event, n, incomplete := parseEscape(data[i:])
			if incomplete {
				return events, data[i:]
			}
			events = append(events, event)
			i += n
		case b == '\r' || b == '\n':
			events = append(events, Event{Key: KeyEnter})
			i++
		case b == '\t':
			events = append(events, Event{Key: KeyTab})
			i++
		case b == 0x7f || b == 0x08:
			events = append(events, Event{Key: KeyBackspace})
			i++
		case b < 0x20:
			if event, ok := controlKey(b); ok {
				events = append(events, event)
			}
			i++
		default:
			if !utf8.FullRune(data[i:]) {
				return events, data[i:]
			}
			r, n := utf8.DecodeRune(data[i:])
			if r != utf8.RuneError || n > 1 {
				events = append(events, Event{Key: KeyRune, Rune: r})
			}
			i += n
		}
	}
	return events, nil
}

func controlKey(b byte) (Event, bool) {
	switch b {
	case 0x03:
		return Event{Key: KeyCtrlC}, true
	case 0x04:
		return Event{Key: KeyCtrlD}, true
	case 0x15:
		return Event{Key: KeyCtrlU}, true
	case 0x06:
		return Event{Key: KeyCtrlF}, true
	case 0x02:
		return Event{Key: KeyCtrlB}, true
	default:
		return Event{}, false
	}
}

func parseEscape(data []byte) (Event, int, bool) {
	if len(data) == 1 {
		return Event{Key: KeyEsc}, 1, false
	}
	switch data[1] {
	case '[':
		for i := 2; i < len(data); i++ {
			if data[i] >= 0x40 && data[i] <= 0x7e {
				params := string(data[2:i])
				return Event{Key: csiKey(params, data[i])}, i + 1, false
			}
		}
		return Event{}, 0, true
	case 'O':
		if len(data) < 3 {
			return Event{}, 0, true
		}
		return Event{Key: ss3Key(data[2])}, 3, false
	default:
		return Event{Key: KeyEsc}, 1, false
	}
}

func csiKey(params string, final byte) Key {
	switch final {
	case 'A':
		return KeyUp
	case 'B':
		return KeyDown
	case 'C':
		return KeyRight
	case 'D':
		return KeyLeft
	case 'H':
		return KeyHome
	case 'F':
		return KeyEnd
	case 'Z':
		return KeyShiftTab
	case '~':
		code, _, _ := strings.Cut(params, ";")
		n, err := strconv.Atoi(code)
		if err != nil {
			return KeyUnknown
		}
		switch n {
		case 1, 7:
			return KeyHome
		case 3:
			return KeyDelete
		case 4, 8:
			return KeyEnd
		case 5:
			return KeyPageUp
		case 6:
			return KeyPageDown
		default:
			return KeyUnknown
		}
	default:
		return KeyUnknown
	}
}

func ss3Key(final byte) Key {
	switch final {
	case 'A':
		return KeyUp
	case 'B':
		return KeyDown
	case 'C':
		return KeyRight
	case 'D':
		return KeyLeft
	case 'H':
		return KeyHome
	case 'F':
		return KeyEnd
	default:
		return KeyUnknown
	}
}
