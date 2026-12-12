# pitwall

![pitwall running on a 4-core VM](docs/screenshot.png)

An F1 pit-wall style system monitor for Linux terminals, in the spirit of htop and btop. Single Go binary, standard library only, reads straight from `/proc`.

Originally built for a small 4-core VM with no temperature sensors, which is why the "tyre temperatures" are CPU core usage rather than real temperatures.

## Install

Needs Linux and Go 1.22 or newer.

```
go install github.com/ananthanandanan/pitwall@latest
```

Or from a clone:

```
git clone https://github.com/ananthanandanan/pitwall
cd pitwall
./install.sh             # builds into ~/.local/bin/pitwall (PREFIX=/dir to change)
```

## Usage

```
pitwall                  # run (1s refresh)
pitwall -i 500ms         # custom refresh
pitwall -dump 120x40     # print one frame and exit (handy for testing)
pitwall -demo            # hide host name, user names, command lines and container names (for screenshots)
```

## What you're looking at

**Stat cards** across the top, each with a sector-coloured dot (purple idle, green fine, yellow busy, red critical):
CPU (throttle), memory (ERS), root disk (fuel) and network (speed trap, dot turns green when DRS is open).

| Panel | Metric |
|---|---|
| **Timing tower** | Processes ranked by CPU (or memory). Position chip, ▴/▾ position changes, team colour = user (root is red, every other user gets a fixed colour), 3-letter driver code, CPU mini-bar, tyre chip = process age (S < 10 min, M < 24 h, H older). P1's time is purple |
| **Driver** | The selected process (or the race leader): user, state, threads, full command line, CPU history and memory share. Shown on taller terminals |
| **Telemetry** | Total CPU trace (braille, auto-scaled 10/25/50/100%) with usr/sys/iowait/steal below. RPM shift lights in the title show the 1-min load per core: 10 LEDs = all cores busy, purple = overloaded |
| **Core traces** | One trace per core, on taller terminals |
| **Tyres** FL/FR/RL/RR | CPU cores (grouped into quarters on >4 cores), coloured cold blue → red hot, with average and peak |
| **Speed trap** | RX above, TX below, mirrored (physical + tailscale, excludes lo/docker/veth). On wide terminals |
| **Constructors** | Docker containers. Team colour per compose project (or container), state chip (RUN, PIT = paused, BOX = restarting, RET = exited), CPU, memory against its limit, PIDs, disk I/O and network, read from each container's cgroup. Processes inside a container wear its team colour in the timing tower. Hidden when Docker isn't available; needs access to the Docker socket |
| **Race control** | Flag changes, new P1 (≥15% CPU), retirements (busy top-5 process exits), DRS, and containers starting, pausing, restarting, exiting or being OOM-killed |
| Flag | Green < 75%, yellow ≥ 75%, red ≥ 92% of worst of CPU (5s avg) / mem / disk; safety car when load > 2× cores |

## Keys

| Key | Action |
|---|---|
| `↑` `↓` / `j` `k`, mouse wheel, click | Select a process (the cursor follows it as ranks change) |
| `PgUp` `PgDn`, `End` | Page through the tower |
| `Esc`, `Home`, `g` | Back to following the race leader |
| `s` | Sort by CPU / memory |
| `t` | Show kernel threads |
| `p` / space | Pause (virtual safety car) |
| `+` / `-` | Faster / slower refresh |
| `q` | Quit |

Needs a truecolor terminal, minimum 80x24.

## License

MIT, see [LICENSE](LICENSE).
