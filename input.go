package main

import (
	"strconv"
	"strings"
)

type key struct {
	name string
	x, y int // 0-based cell, for mouse events
}

// parseKeys decodes one read from the terminal into key events:
// plain characters, arrows/paging escape sequences and SGR mouse reports.
func parseKeys(b []byte) []key {
	var out []key
	for i := 0; i < len(b); {
		c := b[i]
		if c != 0x1b {
			switch c {
			case 3:
				out = append(out, key{name: "ctrl-c"})
			case 4:
				out = append(out, key{name: "ctrl-d"})
			default:
				out = append(out, key{name: string(rune(c))})
			}
			i++
			continue
		}
		// lone ESC
		if i+1 >= len(b) || (b[i+1] != '[' && b[i+1] != 'O') {
			out = append(out, key{name: "esc"})
			i++
			continue
		}
		// CSI / SS3: find the final byte
		j := i + 2
		for j < len(b) && (b[j] < 0x40 || b[j] > 0x7e) {
			j++
		}
		if j >= len(b) {
			break
		}
		params, final := string(b[i+2:j]), b[j]
		i = j + 1
		if strings.HasPrefix(params, "<") && (final == 'M' || final == 'm') {
			f := strings.Split(params[1:], ";")
			if len(f) != 3 {
				continue
			}
			btn, _ := strconv.Atoi(f[0])
			x, _ := strconv.Atoi(f[1])
			y, _ := strconv.Atoi(f[2])
			switch {
			case btn == 64:
				out = append(out, key{name: "wheelup"})
			case btn == 65:
				out = append(out, key{name: "wheeldown"})
			case btn == 0 && final == 'M':
				out = append(out, key{name: "click", x: x - 1, y: y - 1})
			}
			continue
		}
		switch final {
		case 'A':
			out = append(out, key{name: "up"})
		case 'B':
			out = append(out, key{name: "down"})
		case 'H':
			out = append(out, key{name: "home"})
		case 'F':
			out = append(out, key{name: "end"})
		case '~':
			switch params {
			case "5":
				out = append(out, key{name: "pgup"})
			case "6":
				out = append(out, key{name: "pgdn"})
			case "1", "7":
				out = append(out, key{name: "home"})
			case "4", "8":
				out = append(out, key{name: "end"})
			}
		}
	}
	return out
}
