package main

import (
	"errors"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

var errRTF = errors.New("повреждённое форматирование текста")

// Send Clipboard sends the file representation of the selection. Cocoa uses
// RTF for attributed text, sometimes even with an octet-stream content type.
func plainText(input string) (string, error) {
	s := strings.TrimSpace(input)
	if !strings.HasPrefix(s, "{\\rtf1") && !strings.HasPrefix(s, "{\\rtf0") {
		return input, nil
	}
	return readRTF(s)
}

type rtfState struct {
	skip, hidden bool
	uc, cp       int
}

func letter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// Interpret text only. Never load a document into a renderer, open a field,
// follow a hyperlink, or unpack a file. Limit nesting and reject broken groups.
func readRTF(s string) (string, error) {
	state := rtfState{uc: 1, cp: 1252}
	stack := make([]rtfState, 0, 8)
	out := make([]uint16, 0, len(s)/2)
	fallback := 0
	emit := func(r rune) {
		if fallback > 0 {
			fallback--
			return
		}
		if !state.skip && !state.hidden {
			out = utf16.AppendRune(out, r)
		}
	}
	for i := 0; i < len(s); {
		ch := s[i]
		i++
		switch ch {
		case '{':
			if len(stack) >= 128 {
				return "", errRTF
			}
			stack = append(stack, state)
			fallback = 0
		case '}':
			if len(stack) == 0 {
				return "", errRTF
			}
			state = stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			fallback = 0
			if len(stack) == 0 {
				if i != len(s) {
					return "", errRTF
				}
				return string(utf16.Decode(out)), nil
			}
		case '\r', '\n':
		case '\\':
			if i >= len(s) {
				return "", errRTF
			}
			c := s[i]
			i++
			if !letter(c) {
				switch c {
				case '*':
					state.skip = true
				case '\\', '{', '}':
					emit(rune(c))
				case '~':
					emit('\u00a0')
				case '_':
					emit('\u2011')
				case '\r', '\n':
					if c == '\r' && i < len(s) && s[i] == '\n' {
						i++
					}
					emit('\n')
				case '\'':
					if i+2 > len(s) {
						return "", errRTF
					}
					n, e := strconv.ParseUint(s[i:i+2], 16, 8)
					if e != nil {
						return "", errRTF
					}
					i += 2
					if state.skip || state.hidden {
						continue
					}
					if fallback > 0 {
						fallback--
						continue
					}
					if n < 128 {
						emit(rune(n))
						continue
					}
					// Windows code pages used by the iOS and Windows rich text exporters.
					b := byte(n)
					var unit uint16
					if call(kernel, "MultiByteToWideChar", uintptr(state.cp), 0, ptr(&b), 1, ptr(&unit), 1) != 1 {
						return "", errRTF
					}
					runtime.KeepAlive(&b)
					out = append(out, unit)
				}
				continue
			}
			start := i - 1
			for i < len(s) && letter(s[i]) {
				i++
			}
			word := s[start:i]
			start = i
			if i < len(s) && s[i] == '-' {
				i++
			}
			for i < len(s) && s[i] >= '0' && s[i] <= '9' {
				i++
			}
			param := i != start
			n := 0
			if param {
				var err error
				n, err = strconv.Atoi(s[start:i])
				if err != nil {
					return "", errRTF
				}
			}
			if i < len(s) && s[i] == ' ' {
				i++
			}
			if word == "bin" {
				if !param || n < 0 || n > len(s)-i {
					return "", errRTF
				}
				i += n
				continue
			}
			if state.skip {
				continue
			}
			switch word {
			case "fonttbl", "colortbl", "expandedcolortbl", "stylesheet", "info", "pict", "object", "objdata", "filetbl", "fldinst", "datafield", "listtable", "listoverridetable", "xmlnstbl", "generator", "header", "footer", "annotation", "footnote", "shppict", "nonshppict", "themedata", "datastore", "revtbl", "rsidtbl", "pntext", "listtext":
				state.skip = true
			case "v":
				state.hidden = !param || n != 0
			case "plain":
				state.hidden = false
			case "ansicpg":
				if n >= 1250 && n <= 1258 {
					state.cp = n
				}
			case "uc":
				if !param || n < 0 || n > 255 {
					return "", errRTF
				}
				state.uc = n
			case "u":
				if !param || n < -32768 || n > 65535 {
					return "", errRTF
				}
				if !state.hidden {
					out = append(out, uint16(n))
				}
				fallback = state.uc
			case "par", "line", "row":
				emit('\n')
			case "tab", "cell":
				emit('\t')
			case "emdash":
				emit('—')
			case "endash":
				emit('–')
			case "bullet":
				emit('•')
			case "lquote":
				emit('‘')
			case "rquote":
				emit('’')
			case "ldblquote":
				emit('“')
			case "rdblquote":
				emit('”')
			}
		default:
			if ch < 128 {
				emit(rune(ch))
			} else {
				r, n := utf8.DecodeRuneInString(s[i-1:])
				i += n - 1
				emit(r)
			}
		}
	}
	return "", errRTF
}
