# TinyGo PlayStation 2 Demos

This repository contains a few demo projects showcasing the use of TinyGo to create applications on the PlayStation 2 console.
Everything here is provided _AS IS_ and such should not be used for any actual game and/or software development. You are free
to use this as you wish.

This is a hobby project and I'm not a game developer. This project was created for fun only. The write-up is provided in
[my blog](https://rgsilva.com/blog/), so feel free to check it out there.

## Layout

* `demos/` — the programs, one directory each: `flappygopher`, `blend` (a blending check), `cube`
  (a textured, semi-transparent 3D cube), `httpclient`, `httpserver` and `imagestream` (network; the
  last one talks to ps2go's `tools/imageserver.py`), `gokart` (a kart racing game for one or two
  players or the local network).
  The kart keeps everything of its own in `demos/gokart/`: `netping/` measures what talking to its
  server costs a frame (its own program, `make netping`), `sim/` is the simulation, the bots and
  the network protocol, shared by the console and the server, and `server/` is the server, a
  normal Go program for the host (`make build/gokart-server`); `mkassets.sh` and `tools/` make its
  art.
* `tests/` — the harness suite (`suite`), the negative controls (`controls/*`), the
  `tinygo test` example (`gotest`) and the visual checks' steps and reference images (`visual`).

The packages the demos are built on (graphics, controllers, network, fonts, the embedded IOP
modules, the guest side of the test harness), the shared Makefile settings (`ps2.mk`), the Docker
wrapper for the ps2sdk gcc and the PCSX2 harness come from the
[ps2go](https://github.com/rgsilva/ps2go) module, at the version in `go.mod`. Go downloads it on
the first build.

## Building

Currently this requires a custom version of the TinyGo compiler. The custom version is provided
[here](https://github.com/rgsilva/tinygo-ps2), and it requires [this](https://github.com/rgsilva/tinygo-ps2-llvm/tree/ps2/tinygo_22.x)
custom version of the LLVM to work.

`tinygo build -target ps2` does it all: the custom TinyGo compiles the Go code to a MIPS N32
object on the host and links it with the ps2sdk gcc, which runs in the amd64 `ps2dev/ps2dev`
Docker image through ps2go's `tools/mips64r5900el-ps2-elf-gcc` (I'm on an Apple silicon Mac; a native
ps2dev toolchain on `PATH` works too). So you'll need Docker; the image is pulled automatically
on the first build. The target (`targets/ps2.json` in the fork) finds the SDK headers and
libraries through the `PS2DEV` environment variable, which the Makefile sets.

The fork's `net` package is a git submodule: run `git submodule update --init src/net` in the
TinyGo tree once, or the network packages will not build.

Tell the Makefile where your tools are, either in a `config.mk` file next to it (gitignored):

```make
PS2DEV = /path/to/ps2dev      # a copy of the image's /usr/local/ps2dev (headers and libraries)
TINYGO = /path/to/tinygo-ps2/build/tinygo
```

or on the command line (`make PS2DEV=... TINYGO=...`). The ps2dev copy must be the SDK that ps2go
took its IOP modules from (its `iop/SDK` names it; `ps2dev/ps2dev:v2.0.0` for v0.1.0). After that:

* Everything: `make`
* Flappy Gopher: `make flappygopher`
* Test suite: `make tests` (see Testing below)

To build against a local checkout of ps2go, use a Go workspace (gitignored):
`go work init . ../ps2go`. The Makefile follows it.

ELFs end up in `build/`. Use `V=1` to see the commands. `PCSX2_DIR` in `config.mk` points at the
PCSX2 install used by `make check` (default `~/dev/ps2go/tools/pcsx2`). Adding a demo is a directory under `demos/` with a Go main
package plus one line in the `DEMOS` list in the Makefile.

## Testing

There is a headless test harness that runs ELFs in PCSX2 (real BIOS, Null renderer,
no display needed). One-time setup, with a PS2 BIOS dump you own:

```sh
PS2GO=$(go list -m -f '{{.Dir}}' github.com/rgsilva/ps2go)
bash $PS2GO/tools/pcsx2/setup-pcsx2.sh ~/dev/ps2go/tools/pcsx2 /path/to/bios.bin
```

Then:

* `make check` builds `tests/suite/` and runs it: each case prints `PS2GO-CASE <name> PASS|FAIL`
  on the EE serial port, which ends up in PCSX2's log, and the run ends with `PS2GO-RESULT`.
  Cases known to fail on the current runtime are marked `XFail` and reported as `XFAIL`.
* `make check-harness` proves the harness itself with the negative controls in `tests/controls/` (a failing
  case, a hang, a crash, panics, a deadlock, a goroutine stack overflow)
  (a failing case, a hang, an unmapped memory access, an unrecovered panic) which must produce FAIL,
  TIMEOUT, CRASH and CRASH.
* `make run-<demo>` runs any ELF for `TIMEOUT` seconds and streams its serial output. `check-harness`
  also boots Flappy Gopher until it prints `Game start` (`--until`), so a hang during init is caught.
* `make check-gotest` runs Go's own `testing` package on the PS2: `tinygo test -target ps2 ./tests/gotest`
  builds the test binary and runs it in PCSX2 through the harness, which is the target's emulator
  (`PS2GO_HARNESS` points at ps2go's `tools/pcsx2/`). A test failure makes `tinygo test` fail.
* `python3 $PS2GO/tools/pcsx2/ps2test.py --probe 2 build/tests.elf` also reads the guest's stats block
  (heap in use, allocations, current case) over PCSX2's PINE socket while it runs.

The guest side is ps2go's `harness` package: call `harness.Run` with your cases, and use
`harness.Log` (or plain `println`) for output. Goroutines, channels, timers and recover
are all covered by the suite.

## Networking

`ps2net.Up` loads the network modules onto the IOP (DEV9, netman, the ethernet driver, the
TCP/IP stack and its socket RPC), gets a DHCP lease (or applies a static configuration) and
installs the driver behind TinyGo's `net` package: `net.Dial`, `net.Listen`, `net/http` and
friends work from then on. Names are resolved by the driver itself (one A query to the lease's
DNS server; the stack's own resolver is broken over the RPC). Transfers go in 960-byte RPC
pieces and each socket call is a round trip to the IOP, so expect about a megabyte per second.

TLS is ps2go's `tls13`, a TLS 1.3 client in Go (X25519 and P-256, AES-GCM and ChaCha20-Poly1305,
ECDSA, RSA-PSS and Ed25519 server signatures, chains verified with crypto/x509 against Mozilla's
root bundle, 189 KB embedded). TinyGo's own crypto/tls is a stub, so the driver provides the TLS
socket type the `net` package asks for, once the program calls `ps2net.EnableTLS`: `net.DialTLS` and https in `net/http` work unchanged,
and `tls13.Dial` gives the negotiated parameters. A handshake takes about 200 ms in the emulator
and about 4 MB of code. Sync the RTC first (certificate dates), and know that crypto/rand on the
console is a generator seeded from timers, not a hardware source. No resumption, client
certificates or TLS 1.2.

`make check-net` runs `tests/net/` and boots the network demos in PCSX2 with the emulated
ethernet (`ps2test.py --net`: DEV9 through PCSX2's Sockets backend, which needs no privileges;
the harness answers as `host.ps2go` with an echo server, an HTTP server, an HTTPS server with a
certificate made on the spot, and the image server).
The emulator hands out 192.0.2.100 and cannot deliver inbound connections, so listening is an
expected failure there; on the console `httpserver` is reachable from the LAN.

## Memory notes

The GC is conservative. It scans the Go program's own globals (the generated linker script
gathers them into one section) and the stacks; pointer-free globals are moved out of the
scan by TinyGo. Large buffers that never hold Go pointers can be put in the `.ps2go.noscan`
section from C. Objects referenced only from C memory (the ps2sdk heap, DMA buffers) are not
kept alive: keep a Go reference too.

Have fun!
