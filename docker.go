package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Container is one Docker container ("car"), grouped into constructors by
// compose project when it has one.
type Container struct {
	ID      string // 12-char short id
	FullID  string
	Name    string
	Image   string
	State   string // running, exited, paused, restarting, created, dead
	Status  string // human text from docker, e.g. "Up 6 hours"
	Team    string // compose project, or the container name
	Ports   string
	Created int64

	// live stats (running containers only)
	CPU      float64 // percent of one core
	Mem      uint64
	MemMax   uint64 // 0 = no limit
	PIDs     int
	Rx, Tx   float64 // bytes/s
	IO       float64 // bytes/s
	OOMKills uint64
}

type apiContainer struct {
	ID      string            `json:"Id"`
	Names   []string          `json:"Names"`
	Image   string            `json:"Image"`
	State   string            `json:"State"`
	Status  string            `json:"Status"`
	Created int64             `json:"Created"`
	Labels  map[string]string `json:"Labels"`
	Ports   []struct {
		IP          string `json:"IP"`
		PrivatePort int    `json:"PrivatePort"`
		PublicPort  int    `json:"PublicPort"`
	} `json:"Ports"`
}

type cgSample struct {
	usage, io, rx, tx, oom uint64
}

// DockerWatcher lists containers through the Docker socket (in the
// background, so a slow daemon never stalls the UI) and reads live usage
// straight from each container's cgroup.
type DockerWatcher struct {
	sock string

	mu        sync.Mutex
	list      []apiContainer
	reachable bool
	fetched   bool
	fetching  bool
	lastFetch time.Time

	prev   map[string]cgSample
	prevAt time.Time
}

func NewDockerWatcher() *DockerWatcher {
	sock := "/var/run/docker.sock"
	if h := os.Getenv("DOCKER_HOST"); strings.HasPrefix(h, "unix://") {
		sock = strings.TrimPrefix(h, "unix://")
	}
	return &DockerWatcher{sock: sock, prev: map[string]cgSample{}}
}

func (d *DockerWatcher) fetch() {
	client := http.Client{
		Timeout: 2 * time.Second,
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var dl net.Dialer
			return dl.DialContext(ctx, "unix", d.sock)
		}},
	}
	var list []apiContainer
	resp, err := client.Get("http://docker/containers/json?all=1")
	if err == nil {
		err = json.NewDecoder(resp.Body).Decode(&list)
		resp.Body.Close()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.fetching = false
	d.fetched = true
	if err != nil {
		d.reachable = false
		return
	}
	d.reachable, d.list = true, list
}

// Sample returns the latest containers. ok is false until the Docker API
// has answered at least once.
func (d *DockerWatcher) Sample(now time.Time) (cs []Container, ok bool) {
	d.mu.Lock()
	if !d.fetching && now.Sub(d.lastFetch) >= 3*time.Second {
		if _, err := os.Stat(d.sock); err == nil {
			d.fetching, d.lastFetch = true, now
			go d.fetch()
		}
	}
	list, ok := d.list, d.reachable
	d.mu.Unlock()
	if !ok {
		return nil, false
	}

	dt := now.Sub(d.prevAt).Seconds()
	first := d.prevAt.IsZero()
	next := map[string]cgSample{}
	for _, a := range list {
		c := Container{
			FullID: a.ID, Image: a.Image, State: a.State, Status: a.Status, Created: a.Created,
		}
		if len(a.ID) >= 12 {
			c.ID = a.ID[:12]
		}
		if len(a.Names) > 0 {
			c.Name = strings.TrimPrefix(a.Names[0], "/")
		}
		c.Team = c.Name
		if p := a.Labels["com.docker.compose.project"]; p != "" {
			c.Team = p
		}
		var ports []string
		for _, p := range a.Ports {
			if p.PublicPort != 0 {
				ports = append(ports, strconv.Itoa(p.PublicPort))
			}
		}
		c.Ports = strings.Join(dedupe(ports), ",")

		if c.State == "running" || c.State == "paused" {
			if dir := cgroupDir(a.ID); dir != "" {
				s := readCgroup(dir, &c)
				if p, seen := d.prev[a.ID]; seen && !first && dt > 0 {
					if s.usage >= p.usage {
						c.CPU = float64(s.usage-p.usage) / 1e6 / dt * 100
					}
					if s.io >= p.io {
						c.IO = float64(s.io-p.io) / dt
					}
					if s.rx >= p.rx && s.tx >= p.tx {
						c.Rx, c.Tx = float64(s.rx-p.rx)/dt, float64(s.tx-p.tx)/dt
					}
				}
				next[a.ID] = s
			}
		}
		cs = append(cs, c)
	}
	d.prev, d.prevAt = next, now

	sort.Slice(cs, func(i, j int) bool {
		ri, rj := cs[i].State == "running", cs[j].State == "running"
		if ri != rj {
			return ri
		}
		if cs[i].CPU != cs[j].CPU {
			return cs[i].CPU > cs[j].CPU
		}
		return cs[i].Name < cs[j].Name
	})
	return cs, true
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// cgroupDir finds a container's cgroup v2 directory (systemd or cgroupfs driver).
func cgroupDir(id string) string {
	for _, p := range []string{
		"/sys/fs/cgroup/system.slice/docker-" + id + ".scope",
		"/sys/fs/cgroup/docker/" + id,
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	m, _ := filepath.Glob("/sys/fs/cgroup/*/docker-" + id + ".scope")
	if len(m) > 0 {
		return m[0]
	}
	return ""
}

func readKV(path string, keys ...string) map[string]uint64 {
	out := map[string]uint64{}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()
	want := map[string]bool{}
	for _, k := range keys {
		want[k] = true
	}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) == 2 && want[fs[0]] {
			out[fs[0]], _ = strconv.ParseUint(fs[1], 10, 64)
		}
	}
	return out
}

func readUint(path string) uint64 {
	v, _ := strconv.ParseUint(readFileStr(path), 10, 64)
	return v
}

func readCgroup(dir string, c *Container) cgSample {
	var s cgSample
	s.usage = readKV(dir+"/cpu.stat", "usage_usec")["usage_usec"]
	c.Mem = readUint(dir + "/memory.current")
	c.MemMax = readUint(dir + "/memory.max") // "max" parses as 0 = unlimited
	c.PIDs = int(readUint(dir + "/pids.current"))
	s.oom = readKV(dir+"/memory.events", "oom_kill")["oom_kill"]
	c.OOMKills = s.oom

	// io.stat: "8:0 rbytes=.. wbytes=.. ..."
	if b, err := os.ReadFile(dir + "/io.stat"); err == nil {
		for _, f := range strings.Fields(string(b)) {
			if k, v, ok := strings.Cut(f, "="); ok && (k == "rbytes" || k == "wbytes") {
				n, _ := strconv.ParseUint(v, 10, 64)
				s.io += n
			}
		}
	}

	// network: counters of the container's netns, via any of its processes
	if b, err := os.ReadFile(dir + "/cgroup.procs"); err == nil {
		if pid, _, _ := strings.Cut(strings.TrimSpace(string(b)), "\n"); pid != "" {
			if b, err := os.ReadFile("/proc/" + pid + "/net/dev"); err == nil {
				for _, line := range strings.Split(string(b), "\n") {
					name, rest, ok := strings.Cut(line, ":")
					if !ok || strings.TrimSpace(name) == "lo" {
						continue
					}
					fs := strings.Fields(rest)
					if len(fs) >= 9 {
						rx, _ := strconv.ParseUint(fs[0], 10, 64)
						tx, _ := strconv.ParseUint(fs[8], 10, 64)
						s.rx += rx
						s.tx += tx
					}
				}
			}
		}
	}
	return s
}

// containerOf returns the 12-char container id a process belongs to, if any.
func containerOf(pid string) string {
	b, err := os.ReadFile("/proc/" + pid + "/cgroup")
	if err != nil {
		return ""
	}
	s := string(b)
	for _, marker := range []string{"docker-", "/docker/"} {
		if i := strings.Index(s, marker); i >= 0 {
			id := s[i+len(marker):]
			if len(id) >= 64 && isHex(id[:64]) {
				return id[:12]
			}
		}
	}
	return ""
}

func isHex(s string) bool {
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func shortImage(img string) string {
	if i := strings.LastIndexByte(img, '/'); i >= 0 {
		img = img[i+1:]
	}
	if i := strings.IndexByte(img, '@'); i >= 0 {
		img = img[:i]
	}
	return img
}
