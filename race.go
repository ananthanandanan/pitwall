package main

import (
	"fmt"
	"hash/fnv"
	"os"
	"sort"
	"strings"
	"time"
)

// ---------- palette ----------

const (
	cBG     Color = 0x0c0d12
	cRowAlt Color = 0x101118
	cSel    Color = 0x1c2336
	cPanel  Color = 0x15171e
	cChip   Color = 0x252833
	cBorder Color = 0x2b2e3a
	cGrid   Color = 0x1d2029
	cTrack  Color = 0x20232c
	cRed    Color = 0xe10600
	cWhite  Color = 0xeceef2
	cGrey   Color = 0x9aa0ad
	cDim    Color = 0x5a5f70
	cGreen  Color = 0x00d26a
	cYellow Color = 0xffd400
	cOrange Color = 0xff8a00
	cPurple Color = 0xb13cff
	cBlue   Color = 0x3aa0ff
	cTeal   Color = 0x27f4d2
	cBlack  Color = 0x000000
)

var teamPalette = []Color{0x3671c6, 0xff8000, 0x229971, 0xff87bc, 0x64c4ff, 0xb6babd, 0x52e252, 0x6692ff, 0xc92d4b}

func teamColor(user string) Color {
	switch user {
	case "root":
		return 0xe8002d
	case "dev":
		return 0x27f4d2
	}
	h := fnv.New32a()
	h.Write([]byte(user))
	return teamPalette[int(h.Sum32())%len(teamPalette)]
}

func driverCode(comm string) string {
	// hyphenated names: two letters of the first part + first of the last (systemd-journal -> SYJ)
	if parts := strings.FieldsFunc(strings.ToUpper(comm), func(c rune) bool { return c < 'A' || c > 'Z' }); len(parts) > 1 && len(parts[0]) >= 2 {
		return parts[0][:2] + parts[len(parts)-1][:1]
	}
	var r []rune
	for _, c := range strings.ToUpper(comm) {
		if c >= 'A' && c <= 'Z' {
			r = append(r, c)
			if len(r) == 3 {
				break
			}
		}
	}
	for len(r) < 3 {
		r = append(r, '_')
	}
	return string(r)
}

// tyre compound from process age: soft = fresh, hard = long stint
func compound(age float64) (string, Color) {
	switch {
	case age < 600:
		return "S", 0xff3030
	case age < 86400:
		return "M", cYellow
	default:
		return "H", 0xf0f0f0
	}
}

func lerp(a, b Color, t float64) Color {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	ch := func(shift uint) Color {
		x, y := float64((a>>shift)&0xff), float64((b>>shift)&0xff)
		return Color(x+(y-x)*t) << shift
	}
	return ch(16) | ch(8) | ch(0)
}

// heat maps 0..100 to cold blue -> green -> yellow -> orange -> red
func heat(p float64) Color {
	stops := []struct {
		at float64
		c  Color
	}{{0, cBlue}, {30, cGreen}, {60, cYellow}, {80, cOrange}, {95, cRed}}
	if p <= 0 {
		return stops[0].c
	}
	for i := 1; i < len(stops); i++ {
		if p <= stops[i].at {
			a, b := stops[i-1], stops[i]
			return lerp(a.c, b.c, (p-a.at)/(b.at-a.at))
		}
	}
	return cRed
}

// ---------- flags & race control ----------

type Flag int

const (
	FlagGreen Flag = iota
	FlagYellow
	FlagSafetyCar
	FlagRed
)

func (f Flag) chip() (string, Color, Color) {
	switch f {
	case FlagYellow:
		return " YELLOW FLAG ", cBlack, cYellow
	case FlagSafetyCar:
		return " SAFETY CAR ", cBlack, cOrange
	case FlagRed:
		return " RED FLAG ", cWhite, cRed
	}
	return " GREEN FLAG ", cBlack, cGreen
}

type rcMsg struct {
	at    time.Time
	lap   int
	color Color
	text  string
}

type arrow struct {
	up    bool
	until int
}

type App struct {
	col        *Collector
	snap       Snapshot
	ranked     []Proc
	sortMem    bool
	showKernel bool
	paused     bool
	interval   time.Duration
	lap        int
	host       string
	demo       bool // hide host, user names and command lines

	flag       Flag
	flagReason string
	rc         []rcMsg
	prevRank   map[int]int
	arrows     map[int]arrow
	leaderPID  int
	leaderAt   time.Time
	drsOn      bool
	topPIDs    map[int]Proc

	// selection / scrolling in the timing tower
	selPID int // 0 = follow the leader
	selIdx int
	off    int
	phist  map[int][]float64

	// docker: last known state per container, for race control
	cstate    map[string]string
	coom      map[string]uint64
	cname     map[string]string
	cbaseline bool

	// tower geometry from the last draw, for mouse hit-testing
	towerY0, towerRows, towerX0, towerX1 int
}

func NewApp(interval time.Duration) *App {
	h, _ := os.Hostname()
	a := &App{
		col:      NewCollector(),
		interval: interval,
		host:     strings.ToUpper(h),
		prevRank: map[int]int{},
		arrows:   map[int]arrow{},
		topPIDs:  map[int]Proc{},
		phist:    map[int][]float64{},
		cstate:   map[string]string{},
		coom:     map[string]uint64{},
		cname:    map[string]string{},
	}
	return a
}

func (a *App) say(c Color, format string, args ...any) {
	a.rc = append(a.rc, rcMsg{time.Now(), a.lap, c, fmt.Sprintf(format, args...)})
	if len(a.rc) > 100 {
		a.rc = a.rc[len(a.rc)-100:]
	}
}

func (a *App) rank() {
	var ps []Proc
	for _, p := range a.snap.Procs {
		if p.Kernel && !a.showKernel {
			continue
		}
		ps = append(ps, p)
	}
	sort.Slice(ps, func(i, j int) bool {
		if a.sortMem {
			if ps[i].RSS != ps[j].RSS {
				return ps[i].RSS > ps[j].RSS
			}
			return ps[i].CPU > ps[j].CPU
		}
		if ps[i].CPU != ps[j].CPU {
			return ps[i].CPU > ps[j].CPU
		}
		return ps[i].RSS > ps[j].RSS
	})
	a.ranked = ps
	a.syncSel()
}

// syncSel keeps the cursor on the same process as ranks change.
func (a *App) syncSel() {
	if a.selPID == 0 || len(a.ranked) == 0 {
		a.selIdx = 0
		return
	}
	for i, p := range a.ranked {
		if p.PID == a.selPID {
			a.selIdx = i
			return
		}
	}
	// selected process is gone: stay on the same row
	a.selIdx = min(a.selIdx, len(a.ranked)-1)
	a.selPID = a.ranked[a.selIdx].PID
}

func (a *App) moveSel(d int) {
	if len(a.ranked) == 0 {
		return
	}
	a.selIdx = max(0, min(len(a.ranked)-1, a.selIdx+d))
	a.selPID = a.ranked[a.selIdx].PID
}

func (a *App) clearSel() { a.selPID, a.selIdx, a.off = 0, 0, 0 }

func (a *App) selected() (Proc, bool) {
	if a.selIdx < len(a.ranked) {
		return a.ranked[a.selIdx], true
	}
	return Proc{}, false
}

// Tick collects a new sample and runs race control.
func (a *App) Tick() {
	a.snap = a.col.Sample()
	a.lap++
	alive := map[int]bool{}
	for _, p := range a.snap.Procs {
		alive[p.PID] = true
		h := append(a.phist[p.PID], p.CPU)
		if len(h) > 120 {
			h = h[len(h)-120:]
		}
		a.phist[p.PID] = h
	}
	for pid := range a.phist {
		if !alive[pid] {
			delete(a.phist, pid)
		}
	}
	a.rank()

	// position changes (only among moving cars, so idle shuffles don't spam arrows)
	newRank := map[int]int{}
	for i, p := range a.ranked {
		if i >= 40 {
			break
		}
		newRank[p.PID] = i
		if prev, ok := a.prevRank[p.PID]; ok && prev != i && (p.CPU >= 0.5 || a.sortMem) {
			a.arrows[p.PID] = arrow{up: i < prev, until: a.lap + 3}
		}
	}
	a.prevRank = newRank
	for pid, ar := range a.arrows {
		if ar.until < a.lap {
			delete(a.arrows, pid)
		}
	}

	if a.lap == 1 {
		a.say(cGreen, "LIGHTS OUT AND AWAY WE GO · %s · %d CORES · %s RAM",
			a.host, a.snap.NCPU, fmtBytes(a.snap.Mem.Total))
	}
	a.raceControl()
}

// display name for a container (demo mode shows the image name instead)
func (a *App) cName(c Container) string {
	if a.demo {
		n, _, _ := strings.Cut(shortImage(c.Image), ":")
		return n
	}
	return c.Name
}

func (a *App) cTeam(c Container) string {
	if a.demo {
		return a.cName(c)
	}
	return c.Team
}

func (a *App) containerByID(id string) (Container, bool) {
	for _, c := range a.snap.Containers {
		if c.ID == id {
			return c, true
		}
	}
	return Container{}, false
}

// processTeam is the colour of the process's constructor: its container's
// team when it runs in one, otherwise its user.
func (a *App) processTeam(p Proc) Color {
	if p.Container != "" {
		if c, ok := a.containerByID(p.Container); ok {
			return teamColor("ctr:" + a.cTeam(c))
		}
	}
	return teamColor(p.User)
}

func (a *App) dockerControl() {
	s := a.snap
	if !s.DockerOK {
		return
	}
	seen := map[string]bool{}
	for _, c := range s.Containers {
		seen[c.FullID] = true
		name := a.cName(c)
		prev, known := a.cstate[c.FullID]
		if a.cbaseline {
			switch {
			case !known && c.State == "running":
				a.say(cTeal, "NEW CONSTRUCTOR ON TRACK · %s (%s)", name, shortImage(c.Image))
			case known && prev != c.State:
				switch c.State {
				case "running":
					if prev == "paused" {
						a.say(cGreen, "%s LEAVES THE PITS", strings.ToUpper(name))
					} else {
						a.say(cTeal, "%s BACK ON TRACK", strings.ToUpper(name))
					}
				case "paused":
					a.say(cYellow, "%s IN THE PITS · PAUSED", strings.ToUpper(name))
				case "restarting":
					a.say(cOrange, "BOX BOX · %s RESTARTING", strings.ToUpper(name))
				case "exited", "dead":
					a.say(cGrey, "%s RETIRED · %s", strings.ToUpper(name), strings.ToLower(c.Status))
				}
			}
			if c.OOMKills > a.coom[c.FullID] {
				a.say(cRed, "OOM KILL · %s HIT ITS MEMORY LIMIT", strings.ToUpper(name))
			}
		}
		a.cstate[c.FullID] = c.State
		a.coom[c.FullID] = c.OOMKills
		a.cname[c.FullID] = name
	}
	for id, st := range a.cstate {
		if !seen[id] {
			// removed outright (e.g. docker run --rm) while still on track
			if st == "running" || st == "paused" || st == "restarting" {
				a.say(cGrey, "%s RETIRED · REMOVED FROM THE GRID", strings.ToUpper(a.cname[id]))
			}
			delete(a.cstate, id)
			delete(a.coom, id)
			delete(a.cname, id)
		}
	}
	a.cbaseline = true
}

func (a *App) raceControl() {
	a.dockerControl()
	s := a.snap
	alive := map[int]bool{}
	for _, p := range s.Procs {
		alive[p.PID] = true
	}

	// retirements: busy cars from last lap's top 5 that vanished
	for pid, p := range a.topPIDs {
		if !alive[pid] && p.CPU >= 2 {
			a.say(cGrey, "RETIRED · CAR %d %s (%s) OUT OF THE RACE", pid, driverCode(p.Comm), p.Comm)
		}
	}
	a.topPIDs = map[int]Proc{}
	for i, p := range a.ranked {
		if i >= 5 {
			break
		}
		a.topPIDs[p.PID] = p
	}

	// new race leader (CPU mode only, only when it matters)
	if !a.sortMem && len(a.ranked) > 0 {
		l := a.ranked[0]
		if l.PID != a.leaderPID && l.CPU >= 15 && time.Since(a.leaderAt) > 8*time.Second {
			a.say(cPurple, "%s (%s) TAKES P1 · %.1f%% CPU", driverCode(l.Comm), l.Comm, l.CPU)
			a.leaderPID, a.leaderAt = l.PID, time.Now()
		}
	}

	// flags
	h := a.col.CPUHist
	n := min(5, len(h))
	var cpu float64
	for _, v := range h[len(h)-n:] {
		cpu += v
	}
	if n > 0 {
		cpu /= float64(n)
	}
	memPct := pctOf(s.Mem.Used(), s.Mem.Total)
	worst, reason := cpu, fmt.Sprintf("CPU %.0f%%", cpu)
	if memPct > worst {
		worst, reason = memPct, fmt.Sprintf("MEMORY %.0f%%", memPct)
	}
	for _, f := range s.FS {
		if f.Pct() > worst {
			worst, reason = f.Pct(), fmt.Sprintf("DISK %s %.0f%%", f.Mount, f.Pct())
		}
	}
	flag := FlagGreen
	switch {
	case worst >= 92:
		flag = FlagRed
	case s.NCPU > 0 && s.Load[0] > 2*float64(s.NCPU):
		flag, reason = FlagSafetyCar, fmt.Sprintf("LOAD %.2f ON %d CORES", s.Load[0], s.NCPU)
	case worst >= 75:
		flag = FlagYellow
	}
	if a.lap > 1 && flag != a.flag {
		switch flag {
		case FlagGreen:
			a.say(cGreen, "TRACK CLEAR · GREEN FLAG")
		case FlagYellow:
			a.say(cYellow, "YELLOW FLAG · %s", reason)
		case FlagSafetyCar:
			a.say(cOrange, "SAFETY CAR DEPLOYED · %s", reason)
		case FlagRed:
			a.say(cRed, "RED FLAG · SESSION SUSPENDED · %s", reason)
		}
	}
	if a.lap == 1 {
		label, _, c := flag.chip()
		a.say(c, "TRACK STATUS · %s · WORST SECTOR %s", strings.TrimSpace(label), reason)
	}
	a.flag, a.flagReason = flag, reason

	// DRS: heavy network traffic, with hysteresis
	traffic := s.RxRate + s.TxRate
	if !a.drsOn && traffic > 5<<20 {
		a.drsOn = true
		a.say(cGreen, "DRS ENABLED · %s ↓ %s ↑ %s", strings.ToUpper(s.TopIface), fmtRate(s.RxRate), fmtRate(s.TxRate))
	} else if a.drsOn && traffic < 1<<20 {
		a.drsOn = false
	}
}

func pctOf(a, b uint64) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b) * 100
}

// ---------- formatting ----------

func fmtBytes(b uint64) string {
	f := float64(b)
	units := []string{"B", "K", "M", "G", "T", "P"}
	i := 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%dB", b)
	}
	if f < 10 {
		return fmt.Sprintf("%.1f%s", f, units[i])
	}
	return fmt.Sprintf("%.0f%s", f, units[i])
}

func fmtRate(r float64) string {
	if r < 1 {
		return "0 B/s"
	}
	s := fmtBytes(uint64(r))
	if strings.HasSuffix(s, "B") {
		return strings.TrimSuffix(s, "B") + " B/s"
	}
	return s + "B/s"
}

func fmtDur(sec float64) string {
	t := int(sec)
	d, h, m, s := t/86400, t/3600%24, t/60%60, t%60
	if d > 0 {
		return fmt.Sprintf("%dD %02d:%02d:%02d", d, h, m, s)
	}
	return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
}
