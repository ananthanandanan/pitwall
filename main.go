// pitwall: an F1 pit-wall style system monitor for this server.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"
)

var rates = []time.Duration{250 * time.Millisecond, 500 * time.Millisecond, time.Second, 2 * time.Second, 5 * time.Second}

func main() {
	interval := flag.Duration("i", time.Second, "refresh interval")
	dump := flag.String("dump", "", "render one frame at WxH to stdout and exit, e.g. -dump 120x40")
	demo := flag.Bool("demo", false, "hide identifying details (host name, user names, command lines, container names), for screenshots")
	flag.Parse()

	app := NewApp(*interval)
	if *demo {
		app.demo, app.host = true, "DEMO"
	}

	if *dump != "" {
		var w, h int
		if _, err := fmt.Sscanf(*dump, "%dx%d", &w, &h); err != nil {
			fmt.Fprintln(os.Stderr, "pitwall: -dump wants WxH, e.g. 120x40")
			os.Exit(2)
		}
		for i := 0; i < 3; i++ {
			time.Sleep(*interval)
			app.Tick()
		}
		scr := NewScreen(w, h)
		app.Draw(scr)
		os.Stdout.WriteString(scr.Render(false))
		return
	}

	fd := int(os.Stdin.Fd())
	st, err := makeRaw(fd)
	if err != nil {
		fmt.Fprintln(os.Stderr, "pitwall: needs an interactive terminal:", err)
		os.Exit(1)
	}
	out := bufio.NewWriterSize(os.Stdout, 1<<17)
	out.WriteString("\x1b[?1049h\x1b[?25l\x1b[2J\x1b[?1000h\x1b[?1006h")
	out.Flush()
	defer func() {
		os.Stdout.WriteString("\x1b[?1006l\x1b[?1000l\x1b[0m\x1b[?25h\x1b[?1049l")
		restoreTerm(fd, st)
	}()

	keys := make(chan key, 32)
	go func() {
		buf := make([]byte, 256)
		for {
			n, err := os.Stdin.Read(buf)
			if err != nil {
				close(keys)
				return
			}
			for _, k := range parseKeys(buf[:n]) {
				keys <- k
			}
		}
	}()

	sig := make(chan os.Signal, 4)
	signal.Notify(sig, syscall.SIGWINCH, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT)

	draw := func() {
		w, h := termSize(fd)
		if w == 0 {
			w, h = 80, 24
		}
		scr := NewScreen(w, h)
		app.Draw(scr)
		out.WriteString("\x1b[?2026h")
		out.WriteString(scr.Render(true))
		out.WriteString("\x1b[?2026l")
		out.Flush()
	}

	time.Sleep(300 * time.Millisecond) // give the first rate sample a real window
	app.Tick()
	draw()

	ticker := time.NewTicker(app.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if !app.paused {
				app.Tick()
			}
			draw()
		case s := <-sig:
			if s != syscall.SIGWINCH {
				return
			}
			draw()
		case k, ok := <-keys:
			if !ok {
				return
			}
			if quit := handleKey(app, k, ticker); quit {
				return
			}
			draw()
		}
	}
}

func handleKey(app *App, k key, ticker *time.Ticker) (quit bool) {
	page := max(1, app.towerRows-1)
	switch k.name {
	case "q", "Q", "ctrl-c", "ctrl-d":
		return true
	case "up", "k":
		app.moveSel(-1)
	case "down", "j":
		app.moveSel(1)
	case "pgup":
		app.moveSel(-page)
	case "pgdn":
		app.moveSel(page)
	case "home", "g":
		app.clearSel()
	case "end", "G":
		app.moveSel(len(app.ranked))
	case "esc":
		app.clearSel()
	case "wheelup":
		app.moveSel(-3)
	case "wheeldown":
		app.moveSel(3)
	case "click":
		if k.y >= app.towerY0 && k.y < app.towerY0+app.towerRows && k.x >= app.towerX0 && k.x < app.towerX1 {
			idx := app.off + k.y - app.towerY0
			if idx < len(app.ranked) {
				app.selIdx, app.selPID = idx, app.ranked[idx].PID
			}
		}
	case "s", "S":
		app.sortMem = !app.sortMem
		app.prevRank = map[int]int{}
		app.arrows = map[int]arrow{}
		app.rank()
	case "t", "T":
		app.showKernel = !app.showKernel
		app.rank()
	case "p", "P", " ":
		app.paused = !app.paused
		if app.paused {
			app.say(cYellow, "VIRTUAL SAFETY CAR · TELEMETRY PAUSED")
		} else {
			app.say(cGreen, "VSC ENDING · TELEMETRY RESUMED")
		}
	case "+", "=", "-", "_":
		i := 0
		for i < len(rates)-1 && rates[i] < app.interval {
			i++
		}
		if k.name == "+" || k.name == "=" {
			i = max(0, i-1) // faster refresh
		} else {
			i = min(len(rates)-1, i+1)
		}
		app.interval = rates[i]
		ticker.Reset(app.interval)
	}
	return false
}
