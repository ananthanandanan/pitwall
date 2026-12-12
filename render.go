package main

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

const minW, minH = 80, 24

func (a *App) Draw(s *Screen) {
	s.Clear(cBG)
	w, h := s.w, s.h
	if w < minW || h < minH {
		msg := "BOX BOX · TERMINAL TOO SMALL"
		need := fmt.Sprintf("need %dx%d, have %dx%d", minW, minH, w, h)
		s.Text((w-utf8.RuneCountInString(msg))/2, h/2-1, msg, cRed, Keep, true)
		s.Text((w-len(need))/2, h/2, need, cGrey, Keep, false)
		return
	}

	a.drawHeader(s)
	a.drawKerb(s, 1)

	rcMsgs := 2
	if h >= 32 {
		rcMsgs = 3
	}
	if h >= 44 {
		rcMsgs = 4
	}
	rcY := h - 2 - rcMsgs
	bodyY := 2
	bodyH := rcY - bodyY

	L := w * 44 / 100
	L = max(40, min(L, 64))
	a.drawTower(s, 0, bodyY, L, bodyH)
	a.drawRight(s, L+2, bodyY, w-L-3, bodyH)
	a.drawRaceControl(s, rcY, rcMsgs)
	a.drawFooter(s, h-1)
}

// ---------- header ----------

func (a *App) drawHeader(s *Screen) {
	w := s.w
	s.Fill(0, 0, w, 1, cPanel)
	x := s.Text(0, 0, " ▚▚ PITWALL ", cWhite, cRed, true)

	title := a.host + " GP"
	if w >= 110 {
		title = a.host + " GRAND PRIX"
	}
	x = s.Text(x+1, 0, title, cWhite, Keep, true)

	xr := w
	xr = s.TextR(xr, 0, " "+time.Now().Format("15:04:05")+" ", cWhite, cChip, true)
	ft, ffg, fbg := a.flag.chip()
	segs := []struct {
		txt  string
		fg   Color
		bold bool
	}{
		{fmt.Sprintf(" LAP %d ", a.lap), cWhite, true},
		{" UP " + fmtDur(a.snap.Uptime) + " ", cGrey, false},
	}
	// flag chip always shown
	xr = s.TextR(xr-1, 0, ft, ffg, fbg, true)
	for _, sg := range segs {
		if xr-utf8.RuneCountInString(sg.txt) <= x+1 {
			break
		}
		xr = s.TextR(xr, 0, sg.txt, sg.fg, Keep, sg.bold)
	}
	sub := fmt.Sprintf("  %d CORES · %s", a.snap.NCPU, fmtBytes(a.snap.Mem.Total))
	if x+utf8.RuneCountInString(sub) < xr-1 {
		s.Text(x, 0, sub, cGrey, Keep, false)
	}
}

// red/white kerb that creeps along each lap
func (a *App) drawKerb(s *Screen, y int) {
	off := a.lap % 6
	for x := 0; x < s.w; x++ {
		c := cRed
		if ((x+off)/3)%2 == 1 {
			c = cWhite
		}
		s.Set(x, y, '▀', c, cBG, false)
	}
}

func section(s *Screen, x, y, w int, title string) {
	s.Fill(x, y, w, 1, cPanel)
	s.Set(x, y, '▌', cRed, cPanel, false)
	s.Text(x+2, y, title, cWhite, cPanel, true)
}

// ---------- timing tower ----------

func (a *App) drawTower(s *Screen, x0, y0, w, h int) {
	section(s, x0, y0, w, "TIMING TOWER")
	mode := "SORT · CPU"
	if a.sortMem {
		mode = "SORT · MEM"
	}
	s.TextR(x0+w-1, y0, mode, cGrey, Keep, false)

	posX, arrX, barX, codeX, nameX := x0+1, x0+3, x0+5, x0+7, x0+11
	tyreX := x0 + w - 4
	memR := tyreX - 1
	cpuR := memR - 7
	nameW := cpuR - 7 - nameX

	y := y0 + 1
	s.Text(posX, y, " P", cDim, Keep, true)
	s.Text(codeX, y, "DRIVER", cDim, Keep, true)
	s.TextR(cpuR, y, "CPU", cDim, Keep, true)
	s.TextR(memR, y, "MEM", cDim, Keep, true)
	s.Text(tyreX, y, "TYR", cDim, Keep, true)

	rows := h - 2
	for i := 0; i < rows && i < len(a.ranked); i++ {
		p := a.ranked[i]
		yy := y0 + 2 + i
		bg := cBG
		if i%2 == 1 {
			bg = cRowAlt
		}
		s.Fill(x0, yy, w, 1, bg)

		posFg, posBg := cWhite, Keep
		if i == 0 {
			posFg, posBg = cBlack, cWhite
		}
		s.Text(posX, yy, fmt.Sprintf("%2d", i+1), posFg, posBg, true)
		if ar, ok := a.arrows[p.PID]; ok {
			if ar.up {
				s.Set(arrX, yy, '▲', cGreen, Keep, false)
			} else {
				s.Set(arrX, yy, '▼', cRed, Keep, false)
			}
		}
		s.Set(barX, yy, '▌', teamColor(p.User), Keep, false)
		s.Text(codeX, yy, driverCode(p.Comm), cWhite, Keep, true)

		pid := fmt.Sprint(p.PID)
		if nameW < 16 {
			pid = ""
		}
		name := p.Comm
		room := nameW - len(pid) - 1
		if utf8.RuneCountInString(name) > room {
			name = string([]rune(name)[:max(0, room-1)]) + "…"
		}
		s.Text(nameX, yy, name, cGrey, Keep, false)
		s.TextR(nameX+nameW, yy, pid, cDim, Keep, false)

		cpuFg := cWhite
		switch {
		case i == 0 && !a.sortMem && p.CPU >= 0.1:
			cpuFg = cPurple
		case p.CPU < 0.05:
			cpuFg = cDim
		}
		s.TextR(cpuR, yy, fmt.Sprintf("%.1f%%", p.CPU), cpuFg, Keep, true)
		memFg := cGrey
		if i == 0 && a.sortMem {
			memFg = cPurple
		}
		s.TextR(memR, yy, fmtBytes(p.RSS), memFg, Keep, a.sortMem)

		letter, tc := compound(p.Age)
		s.Text(tyreX, yy, "("+letter+")", tc, Keep, true)
	}
}

// ---------- right column ----------

func (a *App) drawRight(s *Screen, x, y, w, h int) {
	sn := a.snap
	const fixed = 13
	extra := h - fixed
	coreRows := 0
	if n := len(sn.Cores); n > 0 && extra-(n+1) >= 8 {
		coreRows = n + 1
	}
	gh := max(2, extra-coreRows)

	row := y
	section(s, x, row, w, "TELEMETRY · THROTTLE")
	s.TextR(x+w-1, row, fmt.Sprintf("CPU %5.1f%%", sn.CPU), heat(sn.CPU), Keep, true)
	row++

	a.drawShiftLights(s, x, row, w)
	row++

	brailleArea(s, x, row, w, gh, a.col.CPUHist)
	row += gh

	a.drawTyres(s, x, row, w)
	row += 3

	if coreRows > 0 {
		section(s, x, row, w, "CORE SECTORS")
		row++
		for i, v := range sn.Cores {
			gauge(s, x, row, w, fmt.Sprintf("C%d", i), v, "")
			row++
		}
	}

	section(s, x, row, w, "POWER UNIT")
	s.TextR(x+w-1, row, fmt.Sprintf("%d TASKS · %d RUN", sn.Tasks, sn.Running), cGrey, Keep, false)
	row++
	m := sn.Mem
	gauge(s, x, row, w, "MEM", pctOf(m.Used(), m.Total), fmtBytes(m.Used())+"/"+fmtBytes(m.Total))
	row++
	gauge(s, x, row, w, "SWAP", pctOf(m.SwapUsed(), m.SwapTotal), fmtBytes(m.SwapUsed())+"/"+fmtBytes(m.SwapTotal))
	row++
	if len(sn.FS) > 0 {
		f := sn.FS[0]
		gauge(s, x, row, w, "DISK", f.Pct(), fmtBytes(f.Used)+"/"+fmtBytes(f.Total))
	}
	row++

	section(s, x, row, w, "SPEED TRAP")
	if a.drsOn {
		s.TextR(x+w-1, row, " DRS ", cBlack, cGreen, true)
	} else {
		s.TextR(x+w-1, row, " DRS ", cDim, cChip, true)
	}
	if sn.TopIface != "" {
		s.TextR(x+w-7, row, strings.ToUpper(sn.TopIface), cGrey, Keep, false)
	}
	row++
	sparkRow(s, x, row, w, "RX ↓", fmtRate(sn.RxRate), a.col.RxHist, 64<<10, cBlue)
	row++
	sparkRow(s, x, row, w, "TX ↑", fmtRate(sn.TxRate), a.col.TxHist, 64<<10, 0x27f4d2)
	row++
	sparkRow(s, x, row, w, "I/O", fmtRate(sn.ReadRate+sn.WriteRate), a.col.IOHist, 256<<10, cOrange)
}

// steering-wheel rev lights driven by load average per core
func (a *App) drawShiftLights(s *Screen, x, y, w int) {
	sn := a.snap
	ratio := 0.0
	if sn.NCPU > 0 {
		ratio = sn.Load[0] / float64(sn.NCPU)
	}
	lit := int(math.Round(ratio * 10)) // 10 LEDs = 100% of cores busy, 15 = 150%
	load := fmt.Sprintf("%.2f %.2f %.2f", sn.Load[0], sn.Load[1], sn.Load[2])
	step := 1
	if w >= 4+30+1+5+len(load) {
		step = 2
		load = "LOAD " + load
	}
	xx := s.Text(x, y, "RPM ", cGrey, Keep, true)
	for i := 0; i < 15; i++ {
		c := cDim
		if i < lit {
			switch {
			case i < 5:
				c = cGreen
			case i < 10:
				c = cRed
			default:
				c = cPurple
			}
		}
		s.Set(xx+i*step, y, '●', c, Keep, false)
	}
	s.TextR(x+w, y, load, cGrey, Keep, false)
}

// four "tyres" = CPU cores (grouped into quarters when there are more than 4)
func (a *App) drawTyres(s *Screen, x, y, w int) {
	cores := a.snap.Cores
	var t [4]float64
	n := len(cores)
	if n > 0 {
		if n >= 4 {
			var cnt [4]int
			for i, v := range cores {
				t[i*4/n] += v
				cnt[i*4/n]++
			}
			for g := range t {
				if cnt[g] > 0 {
					t[g] /= float64(cnt[g])
				}
			}
		} else {
			for g := range t {
				t[g] = cores[g%n]
			}
		}
	}
	tyre := func(xx, yy int, label string, v float64, mirror bool) {
		c := heat(v)
		val := fmt.Sprintf("%3.0f%%", v)
		if !mirror {
			xx = s.Text(xx, yy, label+" ", cGrey, Keep, true)
			xx = s.Text(xx, yy, "▐███▌", c, Keep, false)
			s.Text(xx+1, yy, val, c, Keep, true)
		} else {
			xx = s.Text(xx, yy, val, c, Keep, true)
			xx = s.Text(xx+1, yy, "▐███▌", c, Keep, false)
			s.Text(xx+1, yy, label, cGrey, Keep, true)
		}
	}
	const tw = 2 + 1 + 5 + 1 + 4 // label, gap, tyre, gap, value
	axle := func(yy int) {
		for xx := x + tw + 1; xx < x+w-tw-1; xx++ {
			s.Set(xx, yy, '━', cDim, Keep, false)
		}
	}
	tyre(x, y, "FL", t[0], false)
	axle(y)
	tyre(x+w-tw, y, "FR", t[1], true)

	b := a.snap.Breakdown
	mid := fmt.Sprintf("USR %.0f%%  SYS %.0f%%  IOW %.0f%%  STL %.0f%%", b[0], b[1], b[2], b[3])
	if len(mid) > w {
		mid = fmt.Sprintf("U%.0f S%.0f IO%.0f ST%.0f", b[0], b[1], b[2], b[3])
	}
	s.Text(x+(w-len(mid))/2, y+1, mid, cGrey, Keep, false)

	tyre(x, y+2, "RL", t[2], false)
	axle(y + 2)
	tyre(x+w-tw, y+2, "RR", t[3], true)
}

func gauge(s *Screen, x, y, w int, label string, p float64, detail string) {
	s.Text(x, y, label, cGrey, Keep, true)
	txt := fmt.Sprintf("%s %3.0f%%", detail, p)
	if detail == "" {
		txt = fmt.Sprintf("%3.0f%%", p)
	}
	bw := w - 5 - len(txt) - 1
	lit := int(p/100*float64(bw) + 0.5)
	for i := 0; i < bw; i++ {
		c := cDim
		if i < lit {
			c = heat(float64(i) / float64(bw) * 100)
		}
		s.Set(x+5+i, y, '━', c, Keep, false)
	}
	s.TextR(x+w, y, txt, cWhite, Keep, false)
}

var sparks = []rune("▁▂▃▄▅▆▇█")

func sparkRow(s *Screen, x, y, w int, label, value string, hist []float64, floor float64, c Color) {
	s.Text(x, y, label, cGrey, Keep, true)
	s.TextR(x+w, y, value, cWhite, Keep, true)
	sw := w - 5 - 11
	if sw <= 0 {
		return
	}
	data := hist
	if len(data) > sw {
		data = data[len(data)-sw:]
	}
	peak := floor
	for _, v := range data {
		peak = max(peak, v)
	}
	start := x + 5 + sw - len(data)
	for i := x + 5; i < start; i++ {
		s.Set(i, y, '▁', cDim, Keep, false)
	}
	for i, v := range data {
		idx := int(v / peak * float64(len(sparks)-1))
		fg := c
		if v < 1 {
			fg = cDim
		}
		s.Set(start+i, y, sparks[min(idx, len(sparks)-1)], fg, Keep, false)
	}
}

// filled braille "speed trace", newest sample on the right
func brailleArea(s *Screen, x, y, w, h int, hist []float64) {
	dotsW, dotsH := w*2, h*4
	data := hist
	if len(data) > dotsW {
		data = data[len(data)-dotsW:]
	}
	offset := dotsW - len(data)
	peak := 0.0
	for _, v := range data {
		peak = max(peak, v)
	}
	scale := 100.0
	for _, t := range []float64{10, 25, 50} {
		if peak <= t*0.9 {
			scale = t
			break
		}
	}
	fill := make([]int, dotsW)
	for i, v := range data {
		f := int(math.Round(v / scale * float64(dotsH)))
		if v > 0.5 && f == 0 {
			f = 1
		}
		fill[offset+i] = min(f, dotsH)
	}
	left := [4]rune{0x01, 0x02, 0x04, 0x40}
	right := [4]rune{0x08, 0x10, 0x20, 0x80}
	for cy := 0; cy < h; cy++ {
		rowPct := (1 - float64(cy)/float64(h)) * scale
		col := heat(rowPct)
		for cx := 0; cx < w; cx++ {
			var bits rune
			for r := 0; r < 4; r++ {
				fromBottom := dotsH - 1 - (cy*4 + r)
				if fill[cx*2] > fromBottom {
					bits |= left[r]
				}
				if fill[cx*2+1] > fromBottom {
					bits |= right[r]
				}
			}
			switch {
			case bits != 0:
				s.Set(x+cx, y+cy, 0x2800+bits, col, Keep, false)
			case cy == h-1:
				s.Set(x+cx, y+cy, '⣀', cDim, Keep, false)
			case cy == h/2 && cx%4 == 0:
				s.Set(x+cx, y+cy, '·', cDim, Keep, false)
			}
		}
	}
	s.TextR(x+w, y, fmt.Sprintf("%.0f%%", scale), cDim, Keep, false)
}

// ---------- race control + footer ----------

func sectorColor(v, purple, green, yellow float64) Color {
	switch {
	case v < purple:
		return cPurple
	case v < green:
		return cGreen
	case v < yellow:
		return cYellow
	}
	return cRed
}

func (a *App) drawRaceControl(s *Screen, y, n int) {
	section(s, 0, y, s.w, "RACE CONTROL")
	sn := a.snap
	memPct := pctOf(sn.Mem.Used(), sn.Mem.Total)
	io := (sn.ReadRate + sn.WriteRate) / (1 << 20)
	chips := []struct {
		txt string
		c   Color
	}{
		{fmt.Sprintf(" S1 CPU %.0f%% ", sn.CPU), sectorColor(sn.CPU, 20, 60, 85)},
		{fmt.Sprintf(" S2 MEM %.0f%% ", memPct), sectorColor(memPct, 20, 60, 85)},
		{fmt.Sprintf(" S3 I/O %s ", fmtRate(sn.ReadRate+sn.WriteRate)), sectorColor(io, 1, 20, 100)},
	}
	xr := s.w - 1
	for i := len(chips) - 1; i >= 0; i-- {
		fg := cBlack
		if chips[i].c == cPurple || chips[i].c == cRed {
			fg = cWhite
		}
		xr = s.TextR(xr, y, chips[i].txt, fg, chips[i].c, true) - 1
	}

	for i := 0; i < n && i < len(a.rc); i++ {
		m := a.rc[len(a.rc)-1-i]
		yy := y + 1 + i
		x := s.Text(1, yy, m.at.Format("15:04:05"), cGrey, Keep, false)
		x = s.Text(x+1, yy, fmt.Sprintf("L%-4d", m.lap), cDim, Keep, false)
		s.Set(x+1, yy, '■', m.color, Keep, false)
		fg := cWhite
		if i > 0 {
			fg = cGrey
		}
		txt := m.text
		if room := s.w - (x + 3) - 1; utf8.RuneCountInString(txt) > room {
			txt = string([]rune(txt)[:max(0, room-1)]) + "…"
		}
		s.Text(x+3, yy, txt, fg, Keep, i == 0)
	}
}

func (a *App) drawFooter(s *Screen, y int) {
	s.Fill(0, y, s.w, 1, cPanel)
	keys := []struct{ k, label string }{
		{"Q", "QUIT"}, {"S", "SORT"}, {"K", "KTHREADS"}, {"P", "PAUSE"},
		{"+/-", fmt.Sprintf("RATE %.2gs", a.interval.Seconds())},
	}
	x := 1
	for _, k := range keys {
		x = s.Text(x, y, " "+k.k+" ", cBlack, cGrey, true)
		x = s.Text(x+1, y, k.label, cGrey, Keep, false) + 2
	}
	if a.paused {
		s.TextR(s.w-1, y, " PAUSED · VSC ", cBlack, cYellow, true)
	} else if a.showKernel {
		s.TextR(s.w-1, y, "KERNEL THREADS ON", cDim, Keep, false)
	}
}
