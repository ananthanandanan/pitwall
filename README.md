# pitwall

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
```

## What you're looking at

| Panel | Metric |
|---|---|
| **Timing tower** | Processes ranked by CPU (or memory). 3-letter driver code, team colour = user (root is red, every other user gets a fixed colour), ▲/▼ position changes, P1 time in purple |
| Tyre compound `(S)(M)(H)` | Process age: soft < 10 min, medium < 24 h, hard older |
| **Telemetry · throttle** | Total CPU trace (braille, auto-scaled 10/25/50/100%) |
| RPM shift lights | 1-min load average per core: 10 LEDs = all cores busy, purple = overloaded |
| **Tyres** FL/FR/RL/RR | CPU cores (grouped into quarters on >4 cores), coloured cold blue → red hot; middle row = usr/sys/iowait/steal |
| Core sectors | Per-core bars (tall terminals only) |
| **Power unit** | Memory, swap, root disk |
| **Speed trap** | Network RX/TX (physical + tailscale, excludes lo/docker/veth) and disk I/O; DRS lights above 5 MB/s |
| Flag | Green < 75%, yellow ≥ 75%, red ≥ 92% of worst of CPU(5s avg)/mem/disk; safety car when load > 2× cores |
| **Race control** | Flag changes, new P1 (≥15% CPU), retirements (busy top-5 process exits), DRS |
| Sectors S1/S2/S3 | CPU / mem / I/O: purple idle, green fine, yellow busy, red critical |

Keys: `q` quit · `s` sort CPU/MEM · `k` show kernel threads · `p`/space pause · `+`/`-` faster/slower refresh.

Needs a truecolor terminal, minimum 80x24.

## License

MIT, see [LICENSE](LICENSE).
