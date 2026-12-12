package main

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const clkTck = 100.0 // USER_HZ on Linux
const pageSize = 4096

// ---------- raw readers ----------

// cpuTimes: user nice system idle iowait irq softirq steal
type cpuTimes [8]uint64

func (t cpuTimes) total() uint64 {
	var s uint64
	for _, v := range t {
		s += v
	}
	return s
}

func readCPU() (all cpuTimes, cores []cpuTimes) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "cpu") {
			break
		}
		fs := strings.Fields(line)
		var t cpuTimes
		for i := 0; i < 8 && i+1 < len(fs); i++ {
			t[i], _ = strconv.ParseUint(fs[i+1], 10, 64)
		}
		if fs[0] == "cpu" {
			all = t
		} else {
			cores = append(cores, t)
		}
	}
	return
}

type MemInfo struct {
	Total, Avail, SwapTotal, SwapFree, Cached, Buffers uint64
}

func (m MemInfo) Used() uint64     { return m.Total - m.Avail }
func (m MemInfo) SwapUsed() uint64 { return m.SwapTotal - m.SwapFree }

func readMem() (m MemInfo) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) < 2 {
			continue
		}
		v, _ := strconv.ParseUint(fs[1], 10, 64)
		v *= 1024
		switch fs[0] {
		case "MemTotal:":
			m.Total = v
		case "MemAvailable:":
			m.Avail = v
		case "SwapTotal:":
			m.SwapTotal = v
		case "SwapFree:":
			m.SwapFree = v
		case "Cached:":
			m.Cached = v
		case "Buffers:":
			m.Buffers = v
		}
	}
	return
}

func readFileStr(p string) string {
	b, _ := os.ReadFile(p)
	return strings.TrimSpace(string(b))
}

func readLoad() (l [3]float64, running, total int) {
	fs := strings.Fields(readFileStr("/proc/loadavg"))
	if len(fs) < 4 {
		return
	}
	for i := 0; i < 3; i++ {
		l[i], _ = strconv.ParseFloat(fs[i], 64)
	}
	if rt := strings.SplitN(fs[3], "/", 2); len(rt) == 2 {
		running, _ = strconv.Atoi(rt[0])
		total, _ = strconv.Atoi(rt[1])
	}
	return
}

func readUptime() float64 {
	fs := strings.Fields(readFileStr("/proc/uptime"))
	if len(fs) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(fs[0], 64)
	return v
}

type ifCounters struct{ rx, tx uint64 }

func readNet() map[string]ifCounters {
	out := map[string]ifCounters{}
	f, err := os.Open("/proc/net/dev")
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		i := strings.IndexByte(line, ':')
		if i < 0 {
			continue
		}
		name := strings.TrimSpace(line[:i])
		fs := strings.Fields(line[i+1:])
		if len(fs) < 9 {
			continue
		}
		rx, _ := strconv.ParseUint(fs[0], 10, 64)
		tx, _ := strconv.ParseUint(fs[8], 10, 64)
		out[name] = ifCounters{rx, tx}
	}
	return out
}

// virtual interfaces we don't count toward the "speed trap" total
func ifaceIgnored(n string) bool {
	for _, p := range []string{"lo", "veth", "docker", "br-", "virbr"} {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}

func wholeDisks() map[string]bool {
	m := map[string]bool{}
	ents, _ := os.ReadDir("/sys/block")
	for _, e := range ents {
		n := e.Name()
		if strings.HasPrefix(n, "loop") || strings.HasPrefix(n, "ram") ||
			strings.HasPrefix(n, "zram") || strings.HasPrefix(n, "dm-") || strings.HasPrefix(n, "sr") {
			continue
		}
		m[n] = true
	}
	return m
}

func readDiskIO(disks map[string]bool) (rd, wr uint64) {
	f, err := os.Open("/proc/diskstats")
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) < 10 || !disks[fs[2]] {
			continue
		}
		r, _ := strconv.ParseUint(fs[5], 10, 64)
		w, _ := strconv.ParseUint(fs[9], 10, 64)
		rd += r * 512
		wr += w * 512
	}
	return
}

type FSInfo struct {
	Mount       string
	Total, Used uint64
}

func (f FSInfo) Pct() float64 {
	if f.Total == 0 {
		return 0
	}
	return float64(f.Used) / float64(f.Total) * 100
}

func readFS() []FSInfo {
	var out []FSInfo
	seen := map[string]bool{}
	f, err := os.Open("/proc/mounts")
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) < 3 {
			continue
		}
		switch fs[2] {
		case "ext4", "ext3", "xfs", "btrfs", "zfs", "f2fs":
		default:
			continue
		}
		if seen[fs[0]] {
			continue
		}
		seen[fs[0]] = true
		var st syscall.Statfs_t
		if syscall.Statfs(fs[1], &st) != nil {
			continue
		}
		total := st.Blocks * uint64(st.Bsize)
		free := st.Bavail * uint64(st.Bsize)
		out = append(out, FSInfo{fs[1], total, total - free})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Mount == "/" {
			return true
		}
		if out[j].Mount == "/" {
			return false
		}
		return out[i].Total > out[j].Total
	})
	return out
}

// ---------- processes ----------

type Proc struct {
	PID       int
	Comm      string
	User      string
	CPU       float64 // percent of one core
	RSS       uint64
	Age       float64 // seconds
	State     byte
	Threads   int
	Kernel    bool
	Container string // short docker id, if the process runs in a container
}

var userCache = map[uint32]string{}

func loadUsers() {
	b, err := os.ReadFile("/etc/passwd")
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(b), "\n") {
		fs := strings.Split(line, ":")
		if len(fs) < 3 {
			continue
		}
		if uid, err := strconv.ParseUint(fs[2], 10, 32); err == nil {
			userCache[uint32(uid)] = fs[0]
		}
	}
}

func userName(uid uint32) string {
	if n, ok := userCache[uid]; ok {
		return n
	}
	return strconv.Itoa(int(uid))
}

type procSample struct {
	ticks uint64
	proc  Proc
}

func readProcs(uptime float64) map[int]procSample {
	out := map[int]procSample{}
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return out
	}
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		dir := filepath.Join("/proc", e.Name())
		b, err := os.ReadFile(dir + "/stat")
		if err != nil {
			continue
		}
		s := string(b)
		lp, rp := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
		if lp < 0 || rp < 0 || rp+2 >= len(s) {
			continue
		}
		comm := s[lp+1 : rp]
		fs := strings.Fields(s[rp+2:])
		if len(fs) < 22 {
			continue
		}
		// fs[n-3] == field n of proc(5)
		ppid, _ := strconv.Atoi(fs[1])
		ut, _ := strconv.ParseUint(fs[11], 10, 64)
		st, _ := strconv.ParseUint(fs[12], 10, 64)
		thr, _ := strconv.Atoi(fs[17])
		start, _ := strconv.ParseUint(fs[19], 10, 64)
		rss, _ := strconv.ParseUint(fs[21], 10, 64)
		p := Proc{
			PID: pid, Comm: comm, State: fs[0][0], Threads: thr,
			RSS:    rss * pageSize,
			Age:    uptime - float64(start)/clkTck,
			Kernel: pid == 2 || ppid == 2,
		}
		if !p.Kernel {
			p.Container = containerOf(e.Name())
		}
		if fi, err := os.Stat(dir); err == nil {
			if sys, ok := fi.Sys().(*syscall.Stat_t); ok {
				p.User = userName(sys.Uid)
			}
		}
		out[pid] = procSample{ticks: ut + st, proc: p}
	}
	return out
}

// ---------- collector with history ----------

type Snapshot struct {
	At         time.Time
	CPU        float64    // total busy %
	Breakdown  [4]float64 // usr sys iowait steal %
	Cores      []float64
	Mem        MemInfo
	Load       [3]float64
	Running    int
	Tasks      int
	Uptime     float64
	RxRate     float64
	TxRate     float64
	TopIface   string
	ReadRate   float64
	WriteRate  float64
	FS         []FSInfo
	Procs      []Proc // all, unsorted
	Containers []Container
	DockerOK   bool
	NCPU       int
}

type Collector struct {
	docker    *DockerWatcher
	disks     map[string]bool
	prevAt    time.Time
	prevAll   cpuTimes
	prevCores []cpuTimes
	prevNet   map[string]ifCounters
	prevRd    uint64
	prevWr    uint64
	prevProcs map[int]procSample
	fsAt      time.Time
	fsCache   []FSInfo

	CPUHist  []float64
	CoreHist [][]float64
	RxHist   []float64
	TxHist   []float64
	IOHist   []float64
	PeakCPU  float64
	PeakRx   float64
	PeakIO   float64
}

const histLen = 600

func push(h []float64, v float64) []float64 {
	h = append(h, v)
	if len(h) > histLen {
		h = h[len(h)-histLen:]
	}
	return h
}

func NewCollector() *Collector {
	loadUsers()
	c := &Collector{disks: wholeDisks(), docker: NewDockerWatcher()}
	c.Sample() // prime
	return c
}

func pct(delta, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return float64(delta) / float64(total) * 100
}

func busyPct(cur, prev cpuTimes) float64 {
	dt := cur.total() - prev.total()
	idle := (cur[3] + cur[4]) - (prev[3] + prev[4])
	if dt == 0 {
		return 0
	}
	return 100 - pct(idle, dt)
}

func (c *Collector) Sample() Snapshot {
	now := time.Now()
	dt := now.Sub(c.prevAt).Seconds()
	first := c.prevAt.IsZero()
	if dt <= 0 {
		dt = 1
	}
	s := Snapshot{At: now}

	all, cores := readCPU()
	s.NCPU = len(cores)
	if !first {
		s.CPU = busyPct(all, c.prevAll)
		tot := all.total() - c.prevAll.total()
		s.Breakdown = [4]float64{
			pct((all[0]+all[1])-(c.prevAll[0]+c.prevAll[1]), tot),
			pct((all[2]+all[5]+all[6])-(c.prevAll[2]+c.prevAll[5]+c.prevAll[6]), tot),
			pct(all[4]-c.prevAll[4], tot),
			pct(all[7]-c.prevAll[7], tot),
		}
		for i := range cores {
			if i < len(c.prevCores) {
				s.Cores = append(s.Cores, busyPct(cores[i], c.prevCores[i]))
			}
		}
	}
	if len(s.Cores) != len(cores) {
		s.Cores = make([]float64, len(cores))
	}
	c.prevAll, c.prevCores = all, cores

	s.Mem = readMem()
	s.Load, s.Running, s.Tasks = readLoad()
	s.Uptime = readUptime()

	net := readNet()
	var best float64
	for name, cur := range net {
		if ifaceIgnored(name) {
			continue
		}
		if p, ok := c.prevNet[name]; ok && !first && cur.rx >= p.rx && cur.tx >= p.tx {
			rx, tx := float64(cur.rx-p.rx)/dt, float64(cur.tx-p.tx)/dt
			s.RxRate += rx
			s.TxRate += tx
			if rx+tx >= best {
				best, s.TopIface = rx+tx, name
			}
		}
	}
	c.prevNet = net

	rd, wr := readDiskIO(c.disks)
	if !first && rd >= c.prevRd && wr >= c.prevWr {
		s.ReadRate = float64(rd-c.prevRd) / dt
		s.WriteRate = float64(wr-c.prevWr) / dt
	}
	c.prevRd, c.prevWr = rd, wr

	if now.Sub(c.fsAt) > 10*time.Second {
		c.fsCache, c.fsAt = readFS(), now
	}
	s.FS = c.fsCache

	s.Containers, s.DockerOK = c.docker.Sample(now)

	procs := readProcs(s.Uptime)
	for pid, ps := range procs {
		p := ps.proc
		if prev, ok := c.prevProcs[pid]; ok && !first && ps.ticks >= prev.ticks {
			p.CPU = float64(ps.ticks-prev.ticks) / clkTck / dt * 100
		}
		s.Procs = append(s.Procs, p)
	}
	c.prevProcs = procs
	c.prevAt = now

	if !first {
		c.CPUHist = push(c.CPUHist, s.CPU)
		if len(c.CoreHist) != len(s.Cores) {
			c.CoreHist = make([][]float64, len(s.Cores))
		}
		for i, v := range s.Cores {
			c.CoreHist[i] = push(c.CoreHist[i], v)
		}
		c.RxHist = push(c.RxHist, s.RxRate)
		c.TxHist = push(c.TxHist, s.TxRate)
		c.IOHist = push(c.IOHist, s.ReadRate+s.WriteRate)
		c.PeakCPU = max(c.PeakCPU, s.CPU)
		c.PeakRx = max(c.PeakRx, s.RxRate+s.TxRate)
		c.PeakIO = max(c.PeakIO, s.ReadRate+s.WriteRate)
	}
	return s
}

func readCmdline(pid int) string {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.ReplaceAll(string(b), "\x00", " "))
}
