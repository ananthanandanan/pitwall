package main

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

const minW, minH = 80, 24

func runeLen(s string) int { return utf8.RuneCountInString(s) }

func trunc(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if runeLen(s) <= n {
		return s
	}
	return string([]rune(s)[:max(0, n-1)]) + "…"
}

func (a *App) Draw(s *Screen) {
	s.Clear(cBG)
	w, h := s.w, s.h
	if w < minW || h < minH {
		msg := "BOX BOX · TERMINAL TOO SMALL"
		need := fmt.Sprintf("need %dx%d, have %dx%d", minW, minH, w, h)
		s.Text((w-runeLen(msg))/2, h/2-1, msg, cRed, Keep, true)
		s.Text((w-len(need))/2, h/2, need, cGrey, Keep, false)
		return
	}

	a.drawHeader(s)
	a.drawCards(s, 1)

	bodyY := 5
	bh := h - 1 - bodyY
	L := max(40, min(w*42/100, 72))

	cardH := 0
	if bh >= 26 {
		cardH = 7
	}
	// constructors go on the right when it is wide and tall enough, else under the tower
	conH := a.constructorsHeight()
	rightCon := conH > 0 && w-L >= 84 && rightAvail(bh)-conH >= 10
	leftCon := conH > 0 && !rightCon && bh-cardH-conH >= 12
	towerH := bh - cardH
	if leftCon {
		towerH -= conH
		a.drawConstructors(s, 0, bodyY+towerH, L, conH)
	}
	a.drawTower(s, 0, bodyY, L, towerH)
	if cardH > 0 {
		a.drawDriver(s, 0, bodyY+bh-cardH, L, cardH)
	}
	if !rightCon {
		conH = 0
	}
	a.drawRightCol(s, L, bodyY, w-L, bh, conH)
	a.drawFooter(s, h-1)
}

// ---------- primitives ----------

func box(s *Screen, x, y, w, h int, title string) {
	if w < 4 || h < 2 {
		return
	}
	for i := x + 1; i < x+w-1; i++ {
		s.Set(i, y, '─', cBorder, Keep, false)
		s.Set(i, y+h-1, '─', cBorder, Keep, false)
	}
	for j := y + 1; j < y+h-1; j++ {
		s.Set(x, j, '│', cBorder, Keep, false)
		s.Set(x+w-1, j, '│', cBorder, Keep, false)
	}
	s.Set(x, y, '╭', cBorder, Keep, false)
	s.Set(x+w-1, y, '╮', cBorder, Keep, false)
	s.Set(x, y+h-1, '╰', cBorder, Keep, false)
	s.Set(x+w-1, y+h-1, '╯', cBorder, Keep, false)
	if title != "" {
		s.Set(x+2, y, ' ', cWhite, Keep, false)
		s.Set(x+3, y, '▍', cRed, Keep, false)
		xx := s.Text(x+4, y, title, cWhite, Keep, true)
		s.Set(xx, y, ' ', cWhite, Keep, false)
	}
}

// text on the right of a box's top border; returns its start column
func boxRight(s *Screen, x, y, w int, txt string, fg Color, bold bool) int {
	return s.TextR(x+w-2, y, " "+txt+" ", fg, Keep, bold)
}

func boxFoot(s *Screen, x, y, w, h int, left, right string) {
	yy := y + h - 1
	if left != "" {
		s.Text(x+2, yy, " "+trunc(left, w-6)+" ", cDim, Keep, false)
	}
	if right != "" && runeLen(left)+runeLen(right)+8 < w {
		s.TextR(x+w-2, yy, " "+right+" ", cDim, Keep, false)
	}
}

// gradient meter: colour by position, so a fuller bar runs hotter
func meter(s *Screen, x, y, w int, pct float64) {
	lit := pct / 100 * float64(w)
	for i := 0; i < w; i++ {
		c := cTrack
		if float64(i) < lit-0.3 || (i == 0 && pct >= 0.5) {
			c = heat(float64(i) / float64(max(1, w-1)) * 100)
		}
		s.Set(x+i, y, '■', c, Keep, false)
	}
}

var sparks = []rune("▁▂▃▄▅▆▇█")

func sparkline(s *Screen, x, y, w int, hist []float64, floor float64, c Color) {
	data := hist
	if len(data) > w {
		data = data[len(data)-w:]
	}
	peak := floor
	for _, v := range data {
		peak = max(peak, v)
	}
	start := x + w - len(data)
	for i := x; i < start; i++ {
		s.Set(i, y, '▁', cTrack, Keep, false)
	}
	for i, v := range data {
		idx := min(int(v/peak*float64(len(sparks)-1)+0.5), len(sparks)-1)
		fg := c
		if idx == 0 {
			fg = cTrack
		}
		s.Set(start+i, y, sparks[idx], fg, Keep, false)
	}
}

// brailleFill draws filled columns (one value 0..1 per dot column, 2 per cell).
// up fills from the bottom, otherwise from the top. Empty cells are left alone.
func brailleFill(s *Screen, x, y, w, h int, frac []float64, up bool, col func(cy int) Color) {
	dotsH := h * 4
	fill := make([]int, w*2)
	off := len(fill) - len(frac)
	for i, f := range frac {
		if off+i < 0 {
			continue
		}
		n := int(math.Round(f * float64(dotsH)))
		if f > 0.004 && n == 0 {
			n = 1
		}
		fill[off+i] = min(n, dotsH)
	}
	left := [4]rune{0x01, 0x02, 0x04, 0x40}
	right := [4]rune{0x08, 0x10, 0x20, 0x80}
	for cy := 0; cy < h; cy++ {
		for cx := 0; cx < w; cx++ {
			var bits rune
			for r := 0; r < 4; r++ {
				gr := cy*4 + r
				on := func(n int) bool {
					if up {
						return gr >= dotsH-n
					}
					return gr < n
				}
				if on(fill[cx*2]) {
					bits |= left[r]
				}
				if on(fill[cx*2+1]) {
					bits |= right[r]
				}
			}
			if bits != 0 {
				s.Set(x+cx, y+cy, 0x2800+bits, col(cy), Keep, false)
			}
		}
	}
}

func tail(h []float64, n int) []float64 {
	if len(h) > n {
		return h[len(h)-n:]
	}
	return h
}

// pick a tidy scale ceiling for percentage graphs
func pctScale(data ...[]float64) float64 {
	peak := 0.0
	for _, d := range data {
		for _, v := range d {
			peak = max(peak, v)
		}
	}
	for _, t := range []float64{10, 25, 50} {
		if peak <= t*0.9 {
			return t
		}
	}
	return 100
}

func gridRow(s *Screen, x, y, w int, ch rune) {
	for i := 0; i < w; i++ {
		s.Set(x+i, y, ch, cGrid, Keep, false)
	}
}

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

func fmtAge(sec float64) string {
	t := int(sec)
	switch {
	case t < 60:
		return fmt.Sprintf("%ds", t)
	case t < 3600:
		return fmt.Sprintf("%dm", t/60)
	case t < 86400:
		return fmt.Sprintf("%dh%02dm", t/3600, t/60%60)
	}
	return fmt.Sprintf("%dd%dh", t/86400, t/3600%24)
}

func fmtSpan(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	return fmt.Sprintf("%dm", int(d.Minutes()))
}

// ---------- header ----------

func (a *App) drawHeader(s *Screen) {
	w := s.w
	s.Fill(0, 0, w, 1, cPanel)
	x := s.Text(0, 0, " ▚▚ PITWALL ", cWhite, cRed, true)
	x = s.Text(x+2, 0, a.host+" GRAND PRIX", cWhite, Keep, true)

	xr := s.TextR(w-1, 0, time.Now().Format("15:04:05"), cWhite, Keep, true)
	ft, ffg, fbg := a.flag.chip()
	xr = s.TextR(xr-2, 0, ft, ffg, fbg, true)
	if a.paused {
		xr = s.TextR(xr-1, 0, " PAUSED ", cBlack, cYellow, true)
	}
	for _, t := range []string{fmt.Sprintf("LAP %d", a.lap), "UP " + fmtAge(a.snap.Uptime)} {
		if xr-runeLen(t)-3 <= x+2 {
			break
		}
		xr = s.TextR(xr-3, 0, t, cGrey, Keep, false)
	}
	sub := fmt.Sprintf("%d cores · %s ram", a.snap.NCPU, fmtBytes(a.snap.Mem.Total))
	if x+3+runeLen(sub) < xr-3 {
		s.Text(x+3, 0, sub, cDim, Keep, false)
	}
}

// ---------- stat cards ----------

func (a *App) drawCards(s *Screen, y int) {
	sn := a.snap
	m := sn.Mem
	memPct := pctOf(m.Used(), m.Total)
	var fs FSInfo
	if len(sn.FS) > 0 {
		fs = sn.FS[0]
	}
	io := sn.ReadRate + sn.WriteRate
	netDot := cBlue
	if a.drsOn {
		netDot = cGreen
	}
	iface := strings.ToLower(sn.TopIface)
	if iface == "" {
		iface = "net"
	}
	var netHist []float64
	for i := range a.col.RxHist {
		netHist = append(netHist, a.col.RxHist[i]+a.col.TxHist[i])
	}

	type card struct {
		dot         Color
		short, long string
		value       string
		vfg         Color
		subs        []string // longest first; the first that fits is used
		pct         float64
		spark       []float64
	}
	cards := []card{
		{sectorColor(sn.CPU, 20, 60, 85), "CPU", "S1 · THROTTLE · CPU",
			fmt.Sprintf("%.1f%%", sn.CPU), heat(sn.CPU),
			[]string{fmt.Sprintf("load %.2f %.2f %.2f", sn.Load[0], sn.Load[1], sn.Load[2]), fmt.Sprintf("load %.2f", sn.Load[0])},
			sn.CPU, nil},
		{sectorColor(memPct, 20, 60, 85), "MEMORY", "S2 · ERS · MEMORY",
			fmtBytes(m.Used()) + " / " + fmtBytes(m.Total), cWhite,
			[]string{fmt.Sprintf("%.0f%% · swap %s", memPct, fmtBytes(m.SwapUsed())), fmt.Sprintf("%.0f%%", memPct)},
			memPct, nil},
		{sectorColor(fs.Pct(), 20, 60, 85), "DISK " + fs.Mount, "S3 · FUEL · DISK " + fs.Mount,
			fmtBytes(fs.Used) + " / " + fmtBytes(fs.Total), cWhite,
			[]string{fmt.Sprintf("%.0f%% · io %s", fs.Pct(), fmtRate(io)), fmt.Sprintf("%.0f%%", fs.Pct())},
			fs.Pct(), nil},
		{netDot, "NETWORK", "SPEED TRAP · NETWORK",
			"↓" + fmtRate(sn.RxRate) + " ↑" + fmtRate(sn.TxRate), cWhite,
			[]string{iface},
			0, netHist},
	}

	cw := s.w / len(cards)
	for i, c := range cards {
		x := i * cw
		ww := cw
		if i == len(cards)-1 {
			ww = s.w - x
		}
		box(s, x, y, ww, 4, "")
		title := c.long
		if runeLen(title)+8 > ww {
			title = c.short
		}
		tx := s.Text(x+2, y, " ", cWhite, Keep, false)
		tx = s.Text(tx, y, "●", c.dot, Keep, false)
		tx = s.Text(tx, y, " ", cWhite, Keep, false)
		tx = s.Text(tx, y, title, cGrey, Keep, true)
		s.Text(tx, y, " ", cWhite, Keep, false)

		ix, iw := x+2, ww-4
		vx := s.Text(ix, y+1, trunc(c.value, iw), c.vfg, Keep, true)
		for _, sub := range c.subs {
			if vx+2+runeLen(sub) <= ix+iw {
				s.TextR(ix+iw, y+1, sub, cDim, Keep, false)
				break
			}
		}
		if c.spark != nil {
			sparkline(s, ix, y+2, iw, c.spark, 64<<10, cBlue)
		} else {
			meter(s, ix, y+2, iw, c.pct)
		}
	}
}

// ---------- timing tower ----------

func (a *App) drawTower(s *Screen, x, y, w, h int) {
	box(s, x, y, w, h, "TIMING TOWER")
	cpuC, memC := cWhite, cDim
	if a.sortMem {
		cpuC, memC = cDim, cWhite
	}
	xr := boxRight(s, x, y, w, "MEM", memC, true)
	xr = s.TextR(xr, y, "·", cDim, Keep, false)
	xr = s.TextR(xr, y, " CPU ", cpuC, Keep, true)
	s.TextR(xr, y, " sort", cDim, Keep, false)

	ix, iw := x+1, w-2
	iy := y + 1
	rows := h - 3
	if rows < 1 {
		return
	}

	posX, arrX, barX, codeX, nameX := ix+1, ix+4, ix+5, ix+7, ix+11
	end := ix + iw - 1
	tyreX := end - 3
	memR := tyreX - 1
	cpuR := memR - 7
	barW := 0
	if iw >= 58 {
		barW = 8
	}
	nameEnd := cpuR - 7
	if barW > 0 {
		nameEnd = cpuR - 7 - barW - 1
	}
	showPID := nameEnd-nameX >= 22

	s.Text(posX, iy, "POS", cDim, Keep, false)
	s.Text(codeX, iy, "DRIVER", cDim, Keep, false)
	if showPID {
		s.TextR(nameEnd, iy, "PID", cDim, Keep, false)
	}
	s.TextR(cpuR, iy, "CPU", cDim, Keep, false)
	s.TextR(memR, iy, "MEM", cDim, Keep, false)
	s.Text(tyreX, iy, "TYR", cDim, Keep, false)

	// keep the cursor on screen
	if a.selPID == 0 {
		a.off = 0
	} else {
		if a.selIdx < a.off {
			a.off = a.selIdx
		}
		if a.selIdx >= a.off+rows {
			a.off = a.selIdx - rows + 1
		}
	}
	a.off = max(0, min(a.off, len(a.ranked)-rows))
	a.towerY0, a.towerRows, a.towerX0, a.towerX1 = iy+1, rows, ix, ix+iw

	shown := 0
	for r := 0; r < rows; r++ {
		idx := a.off + r
		if idx >= len(a.ranked) {
			break
		}
		shown++
		p := a.ranked[idx]
		yy := iy + 1 + r
		sel := a.selPID != 0 && idx == a.selIdx
		bg := cBG
		if sel {
			bg = cSel
		} else if r%2 == 1 {
			bg = cRowAlt
		}
		s.Fill(ix, yy, iw, 1, bg)
		if sel {
			s.Set(ix, yy, '▎', cRed, Keep, false)
		}

		pfg, pbg := cWhite, cChip
		if idx == 0 {
			pfg, pbg = cBlack, cWhite
		}
		s.Text(posX, yy, fmt.Sprintf("%2d ", idx+1), pfg, pbg, true)
		if ar, ok := a.arrows[p.PID]; ok {
			if ar.up {
				s.Set(arrX, yy, '▴', cGreen, Keep, true)
			} else {
				s.Set(arrX, yy, '▾', cRed, Keep, true)
			}
		}
		s.Set(barX, yy, '▌', a.processTeam(p), Keep, false)
		codeFg := cWhite
		if sel {
			codeFg = 0xffffff
		}
		s.Text(codeX, yy, driverCode(p.Comm), codeFg, Keep, true)

		nameW := nameEnd - nameX
		if showPID {
			pid := fmt.Sprint(p.PID)
			s.TextR(nameEnd, yy, pid, cDim, Keep, false)
			nameW -= 8
		}
		nfg := cGrey
		if sel {
			nfg = cWhite
		}
		s.Text(nameX, yy, trunc(p.Comm, nameW), nfg, Keep, false)

		if barW > 0 {
			meter(s, cpuR-6-barW-1, yy, barW, min(100, p.CPU))
		}
		cpuFg := cWhite
		switch {
		case idx == 0 && !a.sortMem && p.CPU >= 0.1:
			cpuFg = cPurple
		case p.CPU < 0.05:
			cpuFg = cDim
		}
		s.TextR(cpuR, yy, fmt.Sprintf("%.1f%%", p.CPU), cpuFg, Keep, true)
		memFg := cGrey
		if idx == 0 && a.sortMem {
			memFg = cPurple
		}
		s.TextR(memR, yy, fmtBytes(p.RSS), memFg, Keep, a.sortMem)

		letter, tc := compound(p.Age)
		s.Text(tyreX, yy, " "+letter+" ", cBlack, tc, true)
	}

	left := fmt.Sprintf("%d–%d of %d", a.off+min(1, shown), a.off+shown, len(a.ranked))
	hint := "↑↓ select"
	if a.selPID != 0 {
		hint = "esc leader"
	}
	boxFoot(s, x, y, w, h, left, hint)
}

// ---------- driver card (selected process) ----------

var stateNames = map[byte]string{
	'R': "running", 'S': "sleeping", 'D': "disk wait", 'Z': "zombie",
	'T': "stopped", 't': "traced", 'I': "idle", 'X': "dead",
}

func (a *App) drawDriver(s *Screen, x, y, w, h int) {
	p, ok := a.selected()
	title := "DRIVER"
	if a.selPID == 0 {
		title = "DRIVER · RACE LEADER"
	}
	box(s, x, y, w, h, title)
	if !ok || h < 4 {
		return
	}
	ix, iw, iy := x+2, w-4, y+1

	xx := s.Text(ix, iy, " "+driverCode(p.Comm)+" ", cBlack, a.processTeam(p), true)
	xx = s.Text(xx+1, iy, trunc(p.Comm, iw/2), cWhite, Keep, true)
	s.Text(xx+1, iy, fmt.Sprintf("#%d", p.PID), cDim, Keep, false)
	letter, tc := compound(p.Age)
	xr := s.TextR(ix+iw, iy, fmtAge(p.Age)+" stint", cGrey, Keep, false)
	s.TextR(xr-1, iy, " "+letter+" ", cBlack, tc, true)

	st := stateNames[p.State]
	if st == "" {
		st = string(p.State)
	}
	if h-2 >= 2 {
		user := p.User
		if a.demo && user != "root" {
			user = "user"
		}
		team := "team " + user
		if c, ok := a.containerByID(p.Container); ok {
			team = fmt.Sprintf("constructor %s · user %s", a.cName(c), user)
		}
		s.Text(ix, iy+1, trunc(fmt.Sprintf("%s · %s · %d threads", team, st, p.Threads), iw), cGrey, Keep, false)
	}
	if h-2 >= 3 {
		cmd := readCmdline(p.PID)
		if a.demo || cmd == "" {
			cmd = "[" + p.Comm + "]"
		}
		s.Text(ix, iy+2, trunc(cmd, iw), cDim, Keep, false)
	}
	if h-2 >= 4 {
		val := fmt.Sprintf("%5.1f%%", p.CPU)
		s.Text(ix, iy+3, "CPU", cGrey, Keep, true)
		sparkline(s, ix+5, iy+3, iw-5-len(val)-1, a.phist[p.PID], 5, cPurple)
		s.TextR(ix+iw, iy+3, val, cWhite, Keep, true)
	}
	if h-2 >= 5 {
		mp := pctOf(p.RSS, a.snap.Mem.Total)
		val := fmt.Sprintf("%s %4.1f%%", fmtBytes(p.RSS), mp)
		s.Text(ix, iy+4, "MEM", cGrey, Keep, true)
		meter(s, ix+5, iy+4, iw-5-len(val)-1, mp)
		s.TextR(ix+iw, iy+4, val, cWhite, Keep, true)
	}
}

// ---------- right column ----------

func rightSizes(h int) (rc, tyreH int) {
	rc = max(4, min(h/4, 10))
	tyreH = 7
	if h < 22 {
		tyreH = 5
	}
	return
}

// rows left for telemetry, core traces and constructors
func rightAvail(h int) int {
	rc, tyreH := rightSizes(h)
	return h - tyreH - rc
}

func (a *App) drawRightCol(s *Screen, x, y, w, h, conH int) {
	_, tyreH := rightSizes(h)
	avail := rightAvail(h) - conH
	tele, cores := avail, 0
	if avail >= 20 && len(a.snap.Cores) > 0 {
		tele = avail * 55 / 100
		cores = avail - tele
	}
	row := y
	a.drawTelemetry(s, x, row, w, tele)
	row += tele
	if cores > 0 {
		a.drawCoreTraces(s, x, row, w, cores)
		row += cores
	}
	if conH > 0 {
		a.drawConstructors(s, x, row, w, conH)
		row += conH
	}
	if w >= 84 {
		tw := max(44, w*45/100)
		a.drawTyres(s, x, row, tw, tyreH)
		a.drawSpeedTrap(s, x+tw, row, w-tw, tyreH)
	} else {
		a.drawTyres(s, x, row, w, tyreH)
	}
	row += tyreH
	a.drawRaceControl(s, x, row, w, y+h-row)
}

func (a *App) drawTelemetry(s *Screen, x, y, w, h int) {
	sn := a.snap
	title := "TELEMETRY · CPU TRACE"
	if w < 60 {
		title = "TELEMETRY"
	}
	box(s, x, y, w, h, title)
	titleEnd := x + 5 + runeLen(title)

	xr := boxRight(s, x, y, w, fmt.Sprintf("%.1f%%", sn.CPU), heat(sn.CPU), true)

	// steering-wheel rev lights: 10 LEDs = load equal to core count, 15 = 150%
	ratio := 0.0
	if sn.NCPU > 0 {
		ratio = sn.Load[0] / float64(sn.NCPU)
	}
	lit := int(math.Round(ratio * 10))
	step := 1
	if w >= 76 {
		step = 2
	}
	ledW := 15*step - (step - 1)
	lx := xr - 1 - ledW
	if lx-5 > titleEnd {
		s.Text(lx-5, y, " RPM ", cDim, Keep, true)
		for i := 0; i < 15; i++ {
			c := cTrack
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
			s.Set(lx+i*step, y, '●', c, Keep, false)
			if step == 2 && i < 14 {
				s.Set(lx+i*step+1, y, ' ', cWhite, Keep, false)
			}
		}
		s.Set(lx+ledW, y, ' ', cWhite, Keep, false)
	}

	ix, iy, iw, ih := x+1, y+1, w-2, h-2
	if ih < 2 {
		return
	}
	const gut = 6
	pw := iw - gut - 1
	data := tail(a.col.CPUHist, pw*2)
	scale := pctScale(data)
	gx := ix + gut
	gridRow(s, gx, iy, pw, '┈')
	gridRow(s, gx, iy+ih/2, pw, '┈')
	gridRow(s, gx, iy+ih-1, pw, '⣀')
	s.TextR(gx-1, iy, fmt.Sprintf("%.0f%%", scale), cDim, Keep, false)
	if ih >= 4 {
		s.TextR(gx-1, iy+ih/2, fmt.Sprintf("%.0f%%", scale/2), cDim, Keep, false)
	}
	s.TextR(gx-1, iy+ih-1, "0%", cDim, Keep, false)

	frac := make([]float64, len(data))
	for i, v := range data {
		frac[i] = v / scale
	}
	brailleFill(s, gx, iy, pw, ih, frac, true, func(cy int) Color {
		return heat((1 - (float64(cy)+0.5)/float64(ih)) * scale)
	})

	b := sn.Breakdown
	foot := fmt.Sprintf("usr %.0f%%  sys %.0f%%  iowait %.0f%%  steal %.0f%%", b[0], b[1], b[2], b[3])
	if runeLen(foot)+6 > w {
		foot = fmt.Sprintf("usr %.0f · sys %.0f · io %.0f · st %.0f", b[0], b[1], b[2], b[3])
	}
	boxFoot(s, x, y, w, h, foot, fmtSpan(a.interval*time.Duration(pw*2))+" → now")
}

func (a *App) drawCoreTraces(s *Screen, x, y, w, h int) {
	box(s, x, y, w, h, "CORE TRACES")
	cores := a.snap.Cores
	n := len(cores)
	ix, iy, iw, ih := x+2, y+1, w-4, h-2
	cols := min(n, max(1, (iw+2)/24))
	rows := (n + cols - 1) / cols
	ch := ih / rows
	if ch < 3 {
		for i := 0; i < n && i < ih; i++ {
			s.Text(ix, iy+i, fmt.Sprintf("C%-2d", i), cGrey, Keep, true)
			val := fmt.Sprintf("%3.0f%%", cores[i])
			meter(s, ix+4, iy+i, iw-4-len(val)-1, cores[i])
			s.TextR(ix+iw, iy+i, val, heat(cores[i]), Keep, true)
		}
		return
	}
	cw := (iw - 2*(cols-1)) / cols
	var hists [][]float64
	for i := 0; i < n && i < len(a.col.CoreHist); i++ {
		hists = append(hists, tail(a.col.CoreHist[i], cw*2))
	}
	scale := pctScale(hists...)
	boxRight(s, x, y, w, fmt.Sprintf("scale %.0f%%", scale), cDim, false)
	for i := 0; i < n; i++ {
		cx := ix + (i%cols)*(cw+2)
		cy := iy + (i/cols)*ch
		s.Text(cx, cy, fmt.Sprintf("CORE %d", i), cGrey, Keep, true)
		s.TextR(cx+cw, cy, fmt.Sprintf("%.0f%%", cores[i]), heat(cores[i]), Keep, true)
		gh := ch - 1
		if i/cols < rows-1 {
			gh-- // gap between grid rows
		}
		gridRow(s, cx, cy+gh, cw, '⣀')
		if i < len(hists) {
			frac := make([]float64, len(hists[i]))
			for j, v := range hists[i] {
				frac[j] = v / scale
			}
			brailleFill(s, cx, cy+1, cw, gh, frac, true, func(r int) Color {
				return heat((1 - (float64(r)+0.5)/float64(gh)) * scale)
			})
		}
	}
}

// four tyres = CPU cores (grouped into quarters on bigger machines)
func (a *App) tyreTemps() [4]float64 {
	var t [4]float64
	cores := a.snap.Cores
	n := len(cores)
	if n == 0 {
		return t
	}
	if n < 4 {
		for g := range t {
			t[g] = cores[g%n]
		}
		return t
	}
	var cnt [4]int
	for i, v := range cores {
		t[i*4/n] += v
		cnt[i*4/n]++
	}
	for g := range t {
		t[g] /= float64(cnt[g])
	}
	return t
}

func (a *App) drawTyres(s *Screen, x, y, w, h int) {
	title := "TYRES · CPU CORES"
	if w < 44 {
		title = "TYRES"
	}
	box(s, x, y, w, h, title)
	n := a.snap.NCPU
	if n > 4 {
		boxRight(s, x, y, w, fmt.Sprintf("%d cores · %d/tyre", n, (n+3)/4), cDim, false)
	} else {
		boxRight(s, x, y, w, fmt.Sprintf("%d cores", n), cDim, false)
	}
	t := a.tyreTemps()
	avg, peak := 0.0, 0.0
	for _, v := range a.snap.Cores {
		avg += v
		peak = max(peak, v)
	}
	if n > 0 {
		avg /= float64(n)
	}
	ix, iy, iw, ih := x+2, y+1, w-4, h-2
	axleC := Color(0x3a3e4c)

	if ih >= 5 {
		// rounded 5x2 tyres with an H-shaped chassis between them
		tyre := func(tx, ty int, v float64) {
			c := heat(v)
			s.Text(tx, ty, "▗███▖", c, Keep, false)
			s.Text(tx, ty+1, "▝███▘", c, Keep, false)
		}
		lt, rt := ix+5, ix+iw-10
		for i, pos := range [4]struct {
			lbl      string
			tx, ty   int
			lx       int
			rightLbl bool
		}{
			{"FL", lt, iy, ix, false}, {"FR", rt, iy, ix + iw, true},
			{"RL", lt, iy + 3, ix, false}, {"RR", rt, iy + 3, ix + iw, true},
		} {
			tyre(pos.tx, pos.ty, t[i])
			val := fmt.Sprintf("%.0f%%", t[i])
			if pos.rightLbl {
				s.TextR(pos.lx, pos.ty, pos.lbl, cDim, Keep, true)
				s.TextR(pos.lx, pos.ty+1, val, heat(t[i]), Keep, true)
			} else {
				s.Text(pos.lx, pos.ty, pos.lbl, cDim, Keep, true)
				s.Text(pos.lx, pos.ty+1, val, heat(t[i]), Keep, true)
			}
		}
		a0, a1 := lt+6, rt-1
		mid := (a0 + a1) / 2
		for xx := a0; xx < a1; xx++ {
			s.Set(xx, iy+1, '━', axleC, Keep, false)
			s.Set(xx, iy+3, '━', axleC, Keep, false)
		}
		s.Set(mid, iy+1, '┳', axleC, Keep, false)
		s.Set(mid, iy+2, '┃', axleC, Keep, false)
		s.Set(mid, iy+3, '┻', axleC, Keep, false)
		s.TextR(mid-2, iy+2, fmt.Sprintf("avg %.0f%%", avg), cGrey, Keep, false)
		s.Text(mid+3, iy+2, fmt.Sprintf("peak %.0f%%", peak), cGrey, Keep, false)
		return
	}

	// compact: one row per axle
	row := func(yy int, l, r string, lv, rv float64) {
		xx := s.Text(ix, yy, l+" ", cDim, Keep, true)
		xx = s.Text(xx, yy, "▐███▌", heat(lv), Keep, false)
		s.Text(xx+1, yy, fmt.Sprintf("%.0f%%", lv), heat(lv), Keep, true)
		xr := s.TextR(ix+iw, yy, " "+r, cDim, Keep, true)
		xr = s.TextR(xr, yy, "▐███▌", heat(rv), Keep, false)
		s.TextR(xr-1, yy, fmt.Sprintf("%.0f%%", rv), heat(rv), Keep, true)
	}
	row(iy, "FL", "FR", t[0], t[1])
	mid := fmt.Sprintf("avg %.0f%%  ·  peak %.0f%%", avg, peak)
	s.Text(ix+(iw-runeLen(mid))/2, iy+1, mid, cGrey, Keep, false)
	if ih >= 3 {
		row(iy+2, "RL", "RR", t[2], t[3])
	}
}

func (a *App) drawSpeedTrap(s *Screen, x, y, w, h int) {
	sn := a.snap
	box(s, x, y, w, h, "SPEED TRAP")
	if a.drsOn {
		s.TextR(x+w-2, y, " DRS ", cBlack, cGreen, true)
	} else {
		s.TextR(x+w-2, y, " DRS ", cDim, cChip, true)
	}
	ix, iy, iw, ih := x+2, y+1, w-4, h-2
	const lab = 13
	gx, gw := ix+lab, iw-lab
	half := ih / 2
	rx := tail(a.col.RxHist, gw*2)
	tx := tail(a.col.TxHist, gw*2)
	scale := 64.0 * 1024
	for i := range rx {
		scale = max(scale, rx[i], tx[i])
	}

	s.Text(ix, iy, "↓ RX", cBlue, Keep, true)
	s.Text(ix, iy+1, fmtRate(sn.RxRate), cWhite, Keep, true)
	s.Text(ix, iy+ih-2, "↑ TX", cTeal, Keep, true)
	s.Text(ix, iy+ih-1, fmtRate(sn.TxRate), cWhite, Keep, true)
	if ih%2 == 1 {
		gridRow(s, gx, iy+half, gw, '─')
		if sn.TopIface != "" && ih >= 5 {
			s.Text(ix, iy+half, strings.ToLower(sn.TopIface), cDim, Keep, false)
		}
	}
	fr := func(d []float64) []float64 {
		out := make([]float64, len(d))
		for i, v := range d {
			out[i] = v / scale
		}
		return out
	}
	brailleFill(s, gx, iy, gw, half, fr(rx), true, func(int) Color { return cBlue })
	brailleFill(s, gx, iy+ih-half, gw, half, fr(tx), false, func(int) Color { return cTeal })
	boxFoot(s, x, y, w, h, "", "peak "+fmtRate(scale))
}

func (a *App) drawRaceControl(s *Screen, x, y, w, h int) {
	box(s, x, y, w, h, "RACE CONTROL")
	if r := "worst sector " + strings.ToLower(a.flagReason); a.flagReason != "" && runeLen(r)+24 < w {
		boxRight(s, x, y, w, r, cDim, false)
	} else if r := strings.ToLower(a.flagReason); a.flagReason != "" && runeLen(r)+24 < w {
		boxRight(s, x, y, w, r, cDim, false)
	}
	ix, iy, iw, ih := x+2, y+1, w-4, h-2
	if len(a.rc) == 0 {
		s.Text(ix, iy, "No incidents.", cDim, Keep, false)
		return
	}
	for i := 0; i < ih && i < len(a.rc); i++ {
		m := a.rc[len(a.rc)-1-i]
		yy := iy + i
		xx := s.Text(ix, yy, m.at.Format("15:04:05"), cDim, Keep, false)
		s.Set(xx+1, yy, '▍', m.color, Keep, false)
		lap := fmt.Sprintf("L%d", m.lap)
		fg := cWhite
		if i > 0 {
			fg = cGrey
		}
		room := ix + iw - (xx + 3) - len(lap) - 1
		s.Text(xx+3, yy, trunc(m.text, room), fg, Keep, i == 0)
		s.TextR(ix+iw, yy, lap, cDim, Keep, false)
	}
}

// ---------- footer ----------

func (a *App) drawFooter(s *Screen, y int) {
	keys := [][2]string{
		{"↑↓", "select"}, {"esc", "leader"}, {"s", "sort"}, {"t", "kthreads"},
		{"p", "pause"}, {"+/-", "rate"}, {"q", "quit"},
	}
	right := a.interval.String()
	if a.showKernel {
		right = "kthreads on · " + right
	}
	gap := 3
	if s.w < 100 {
		gap = 2
	}
	x := 1
	for _, k := range keys {
		if x+runeLen(k[0])+runeLen(k[1])+1 > s.w-runeLen(right)-3 {
			break
		}
		x = s.Text(x, y, k[0], cWhite, Keep, true)
		x = s.Text(x+1, y, k[1], cDim, Keep, false) + gap
	}
	s.TextR(s.w-1, y, right, cDim, Keep, false)
}

// ---------- constructors (docker) ----------

func (a *App) constructorsHeight() int {
	if !a.snap.DockerOK {
		return 0
	}
	n := len(a.snap.Containers)
	if n == 0 {
		return 3
	}
	return min(n, 8) + 3
}

var containerChips = map[string]struct {
	txt    string
	fg, bg Color
}{
	"running":    {" RUN ", cBlack, cGreen},
	"paused":     {" PIT ", cBlack, cYellow},
	"restarting": {" BOX ", cBlack, cOrange},
	"exited":     {" RET ", cGrey, cChip},
	"dead":       {" DNF ", cWhite, cRed},
	"created":    {" GRD ", cGrey, cChip},
}

func (a *App) drawConstructors(s *Screen, x, y, w, h int) {
	cs := a.snap.Containers
	running := 0
	for _, c := range cs {
		if c.State == "running" {
			running++
		}
	}
	title := "CONSTRUCTORS · DOCKER"
	if w < 50 {
		title = "CONSTRUCTORS"
	}
	box(s, x, y, w, h, title)
	sub := fmt.Sprintf("%d on track · %d total", running, len(cs))
	if runeLen(title)+runeLen(sub)+10 > w {
		sub = fmt.Sprintf("%d/%d", running, len(cs))
	}
	boxRight(s, x, y, w, sub, cDim, false)
	ix, iy, iw := x+2, y+1, w-4
	if len(cs) == 0 {
		s.Text(ix, iy, "No containers on the grid.", cDim, Keep, false)
		return
	}

	// columns, right to left; wider panels get more of them
	type col struct {
		name  string
		width int
		min   int // panel inner width needed to show it
	}
	memW := 7
	for _, c := range cs {
		if c.MemMax > 0 {
			memW = 15
		}
	}
	cols := []col{
		{"NET ↓↑", 17, 104}, {"I/O", 9, 92}, {"PIDS", 5, 70},
		{"MEM", memW, 0}, {"CPU", 6, 0}, {"", 9, 60}, // "" = cpu meter
	}
	var shown []col
	used := 0
	for _, c := range cols {
		if iw >= c.min {
			shown = append(shown, c)
			used += c.width + 1
		}
	}
	nameX := ix + 2
	chipX := ix + iw - used - 5
	nameW := chipX - 1 - nameX
	showImage := nameW >= 34

	// header
	s.Text(nameX, iy, "CAR", cDim, Keep, false)
	xr := ix + iw
	for _, c := range shown {
		if c.name != "" {
			s.TextR(xr, iy, c.name, cDim, Keep, false)
		}
		xr -= c.width + 1
	}

	for i, c := range cs {
		if i >= h-3 {
			break
		}
		yy := iy + 1 + i
		live := c.State == "running" || c.State == "paused"
		s.Set(ix, yy, '▌', teamColor("ctr:"+a.cTeam(c)), Keep, false)
		name := a.cName(c)
		nfg := cWhite
		if !live {
			nfg = cDim
		}
		nx := s.Text(nameX, yy, trunc(name, nameW), nfg, Keep, true)
		if showImage {
			extra := shortImage(c.Image)
			if c.Ports != "" && !a.demo {
				extra += " · :" + c.Ports
			}
			if room := nameX + nameW - nx - 2; room > 6 {
				s.Text(nx+2, yy, trunc(extra, room), cDim, Keep, false)
			}
		}
		chip, ok := containerChips[c.State]
		if !ok {
			chip = containerChips["created"]
			chip.txt = " " + strings.ToUpper(trunc(c.State, 3)) + " "
		}
		s.Text(chipX, yy, chip.txt, chip.fg, chip.bg, true)

		xr := ix + iw
		for _, col := range shown {
			if !live {
				if col.name == "MEM" {
					s.TextR(xr, yy, trunc(strings.ToLower(c.Status), col.width), cDim, Keep, false)
				}
				xr -= col.width + 1
				continue
			}
			switch col.name {
			case "NET ↓↑":
				s.TextR(xr, yy, fmtRate(c.Rx)+" "+fmtRate(c.Tx), cGrey, Keep, false)
			case "I/O":
				s.TextR(xr, yy, fmtRate(c.IO), cGrey, Keep, false)
			case "PIDS":
				s.TextR(xr, yy, fmt.Sprint(c.PIDs), cGrey, Keep, false)
			case "MEM":
				txt := fmtBytes(c.Mem)
				fg := cWhite
				if c.MemMax > 0 {
					txt += " / " + fmtBytes(c.MemMax)
					fg = heat(pctOf(c.Mem, c.MemMax))
				}
				s.TextR(xr, yy, txt, fg, Keep, false)
			case "CPU":
				fg := cWhite
				if c.CPU < 0.05 {
					fg = cDim
				}
				s.TextR(xr, yy, fmt.Sprintf("%.1f%%", c.CPU), fg, Keep, true)
			case "":
				meter(s, xr-col.width+1, yy, col.width-1, min(100, c.CPU))
			}
			xr -= col.width + 1
		}
	}
	if extra := len(cs) - (h - 3); extra > 0 {
		boxFoot(s, x, y, w, h, fmt.Sprintf("+%d more", extra), "")
	}
}
