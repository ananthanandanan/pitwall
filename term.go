package main

import (
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"
	"unsafe"
)

// ---------- raw terminal (stdlib only) ----------

type termState struct{ orig syscall.Termios }

func ioctl(fd, req uintptr, arg unsafe.Pointer) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(arg)); e != 0 {
		return e
	}
	return nil
}

func makeRaw(fd int) (*termState, error) {
	var t syscall.Termios
	if err := ioctl(uintptr(fd), syscall.TCGETS, unsafe.Pointer(&t)); err != nil {
		return nil, err
	}
	st := &termState{orig: t}
	t.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP |
		syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	t.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	t.Cflag &^= syscall.CSIZE | syscall.PARENB
	t.Cflag |= syscall.CS8
	t.Cc[syscall.VMIN] = 1
	t.Cc[syscall.VTIME] = 0
	if err := ioctl(uintptr(fd), syscall.TCSETS, unsafe.Pointer(&t)); err != nil {
		return nil, err
	}
	return st, nil
}

func restoreTerm(fd int, st *termState) {
	_ = ioctl(uintptr(fd), syscall.TCSETS, unsafe.Pointer(&st.orig))
}

func termSize(fd int) (w, h int) {
	var ws struct{ Row, Col, X, Y uint16 }
	if err := ioctl(uintptr(fd), syscall.TIOCGWINSZ, unsafe.Pointer(&ws)); err != nil || ws.Col == 0 {
		return 0, 0
	}
	return int(ws.Col), int(ws.Row)
}

// ---------- cell screen buffer ----------

type Color uint32

// Keep means "leave the existing background colour of the cell".
const Keep Color = 0xFF000000

type cell struct {
	ch     rune
	fg, bg Color
	bold   bool
}

type Screen struct {
	w, h  int
	cells []cell
}

func NewScreen(w, h int) *Screen {
	s := &Screen{w: w, h: h, cells: make([]cell, w*h)}
	s.Clear(cBG)
	return s
}

func (s *Screen) Clear(bg Color) {
	for i := range s.cells {
		s.cells[i] = cell{' ', cWhite, bg, false}
	}
}

func (s *Screen) Set(x, y int, ch rune, fg, bg Color, bold bool) {
	if x < 0 || y < 0 || x >= s.w || y >= s.h {
		return
	}
	c := &s.cells[y*s.w+x]
	c.ch, c.fg, c.bold = ch, fg, bold
	if bg != Keep {
		c.bg = bg
	}
}

// Text draws str and returns the x position after it.
func (s *Screen) Text(x, y int, str string, fg, bg Color, bold bool) int {
	for _, r := range str {
		s.Set(x, y, r, fg, bg, bold)
		x++
	}
	return x
}

// TextR draws str right-aligned so it ends at column xr (exclusive).
func (s *Screen) TextR(xr, y int, str string, fg, bg Color, bold bool) int {
	x := xr - utf8.RuneCountInString(str)
	s.Text(x, y, str, fg, bg, bold)
	return x
}

func (s *Screen) Fill(x, y, w, h int, bg Color) {
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			s.Set(xx, yy, ' ', cWhite, bg, false)
		}
	}
}

func sgr(b *strings.Builder, c cell) {
	b.WriteString("\x1b[0")
	if c.bold {
		b.WriteString(";1")
	}
	b.WriteString(";38;2;")
	rgb(b, c.fg)
	b.WriteString(";48;2;")
	rgb(b, c.bg)
	b.WriteByte('m')
}

func rgb(b *strings.Builder, c Color) {
	b.WriteString(strconv.Itoa(int(c>>16) & 0xff))
	b.WriteByte(';')
	b.WriteString(strconv.Itoa(int(c>>8) & 0xff))
	b.WriteByte(';')
	b.WriteString(strconv.Itoa(int(c) & 0xff))
}

// Render returns the full frame as ANSI escapes (truecolor).
func (s *Screen) Render(positioned bool) string {
	var b strings.Builder
	b.Grow(s.w * s.h * 8)
	for y := 0; y < s.h; y++ {
		if positioned {
			b.WriteString("\x1b[")
			b.WriteString(strconv.Itoa(y + 1))
			b.WriteString(";1H")
		}
		var last cell
		first := true
		for x := 0; x < s.w; x++ {
			c := s.cells[y*s.w+x]
			if first || c.fg != last.fg || c.bg != last.bg || c.bold != last.bold {
				sgr(&b, c)
				last, first = c, false
			}
			b.WriteRune(c.ch)
		}
		b.WriteString("\x1b[0m")
		if !positioned {
			b.WriteByte('\n')
		}
	}
	return b.String()
}
