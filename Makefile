# TinyGo PlayStation 2 demos.
#
# `tinygo build -target ps2` does it all: the custom TinyGo compiles the Go
# code to a MIPS N32 object and links it with the ps2sdk gcc (targets/ps2.json
# in the fork names the linker, the SDK paths through $PS2DEV, and the linker
# script targets/ps2.ld). The gcc runs in the ps2dev/ps2dev Docker image
# through tools/mips64r5900el-ps2-elf-gcc unless a native toolchain is on PATH.
#
# Local settings go in config.mk (gitignored) or on the command line:
#   PS2DEV  ps2dev tree: headers and libraries (a copy extracted from the image)
#   TINYGO  custom tinygo binary
#   IMAGE   docker image with the ps2sdk toolchain (pinned tag; keep PS2DEV in sync)
#   PCSX2_DIR  PCSX2 install for `make check` (see tools/pcsx2/setup-pcsx2.sh)
# Use V=1 for verbose output.

-include config.mk

PS2DEV ?= /usr/local/ps2dev
TINYGO ?= tinygo
IMAGE  ?= ps2dev/ps2dev:v2.0.0
PCSX2_DIR ?= $(HOME)/dev/ps2go/tools/pcsx2
PYTHON ?= python3
V      ?= 0

# ---------------------------------------------------------------------------
# Demos: each demo is a directory under demos/ with a Go main package.
# Assets and IOP modules are embedded (go:embed); the IOP modules are copied
# from the ps2sdk in the image. `make <name>` builds build/<name>.elf.
# ---------------------------------------------------------------------------

DEMOS = flappygopher blend cube httpclient httpserver imagestream gokart netping

# Per-program knobs: <name>_TINYGO_FLAGS and <name>_LIBC_HEAP. Libraries are
# declared by the packages that use them (#cgo LDFLAGS lines).
flappygopher_TINYGO_FLAGS =

# EE memory map, decided here at link time (32 MB of RAM, the first 1 MB is
# the kernel's): program | libc heap | Go heap | stack. The libc heap (gsKit
# structures, C mallocs) is LIBC_HEAP bytes after the program, capped there by
# crt0/SetupHeap; the Go heap is everything up to the stack. Override per
# program with <name>_LIBC_HEAP.
LIBC_HEAP ?= 4*1024*1024

# The test suite (tests/suite) and the harness's negative controls
# (tests/controls/*) are built like demos; `make check` runs them in PCSX2
# (tools/pcsx2/ps2test.py).
TESTS = tests net
CONTROLS = fail hang crash panic deadlock gopanic stackoverflow

# Source directory of each program (build/<name>.elf comes from ./$(dir_<name>)).
$(foreach d,$(DEMOS),$(eval dir_$d = demos/$d))
$(foreach c,$(CONTROLS),$(eval dir_$c = tests/controls/$c))
dir_tests = tests/suite
dir_net = tests/net

# IOP modules embedded by the iop package, taken from the ps2sdk.
IRX = freesio2 freepad ps2dev9 netman smap ps2ip-nm ps2ip ps2ips
IRX_FILES = $(addprefix lib/iop/,$(addsuffix .irx,$(IRX)))
# Raw GS textures made from the demos' PNGs (rule below).
RAW_FILES = $(patsubst %.png,%.raw,$(wildcard demos/*/assets/*.png)) \
	$(wildcard demos/gokart/assets/kart_red.clut.raw demos/gokart/assets/hero_red.clut.raw \
	  demos/gokart/assets/*.mask.raw)

# ---------------------------------------------------------------------------
# Tools and flags
# ---------------------------------------------------------------------------

BUILD = build
Q = $(if $(filter 1,$(V)),,@)
# Flags live here, so rebuild when the Makefile (or config.mk) changes.
MAKEFILES_ = Makefile $(wildcard config.mk)

DOCKER = docker run --rm $(if $(MAKE_TERMOUT),-t) --user=$(shell id -u):$(shell id -g) \
         -v $(CURDIR):/src -w /src $(IMAGE)

# Bootable CD images (tools/mkiso.py): SYSTEM.CNF plus the ELF under its 8.3
# name, <name>_ISO_NAME or the demo's name uppercased and cut to 8. Burn as
# a single-session CD-R; a modchipped console (or PCSX2) boots it.
flappygopher_ISO_NAME = FLAPPY.ELF
httpclient_ISO_NAME = HTTPCLI.ELF
httpserver_ISO_NAME = HTTPSRV.ELF
imagestream_ISO_NAME = IMAGES.ELF
iso_name = $(or $($(1)_ISO_NAME),$(shell echo $(1) | tr a-z A-Z | cut -c1-8).ELF)

# Precise GC (pointer-free objects are not scanned: faster collections with
# buffers and tables, slower with many small pointer-heavy objects) and speed
# over size. Measured on the suite, 2026-09-04: idle collection 7.7 ms vs
# 14.4 ms, 10k interior pointers 10 ms vs 40 ms, suite 6.4 s vs 7.9 s, code
# +15%.
TINYGO_FLAGS = -gc precise -opt 2 -target ps2 $(if $(filter 1,$(V)),-x)
# What tinygo needs from the environment: the SDK root for targets/ps2.json
# and the gcc (wrapper) on PATH.
TINYGO_ENV = PS2DEV=$(PS2DEV) PS2DEV_IMAGE=$(IMAGE) PATH=$(CURDIR)/tools:$$PATH \
             TINYGOROOT=$$($(TINYGO) env TINYGOROOT) \
             PS2GO_HARNESS=$(CURDIR)/tools/pcsx2 PS2GO_PCSX2_DIR=$(PCSX2_DIR)

# ---------------------------------------------------------------------------
# Rules
# ---------------------------------------------------------------------------

.PHONY: all $(DEMOS) $(TESTS) $(CONTROLS) iso check check-iso check-net check-harness check-gotest check-visual visual-refs shell clean
.DELETE_ON_ERROR:

all: $(DEMOS) $(TESTS)

$(DEMOS) $(TESTS) $(CONTROLS): %: $(BUILD)/%.elf

$(BUILD):
	$(Q)mkdir -p $@

# Programs import the shared packages, so depend on all their sources (Go,
# and the C files cgo compiles) and on the embedded IOP modules.
GO_SOURCES := $(shell find . \( -name '*.go' -o -name '*.c' -o -name '*.h' -o -name '*.S' -o -name '*.fnt' \) -not -path './$(BUILD)/*')
$(BUILD)/%.elf: $(GO_SOURCES) $(IRX_FILES) $(RAW_FILES) $(MAKEFILES_) | $(BUILD)
	@echo "  TINYGO  $@"
	$(Q)mkdir -p $(@D)
	$(Q)$(TINYGO_ENV) $(TINYGO) build $(TINYGO_FLAGS) $($*_TINYGO_FLAGS) \
	  -ldflags '-extldflags "-Wl,--defsym=_heap_size=$(or $($*_LIBC_HEAP),$(LIBC_HEAP))"' -o $@ ./$(dir_$*)

# Raw GS textures (CT32, alpha 0..0x80; CT16 for *.16.png) from the PNGs
# next to them. They are tracked in git; the rule keeps them current (and
# make must not delete them as intermediates).
.SECONDARY: $(RAW_FILES) $(IRX_FILES)
%.16.raw: %.16.png tools/png2raw.py
	@echo "  PNG2RAW $@ (CT16)"
	$(Q)$(PYTHON) tools/png2raw.py --ct16 $< $@
# GoKart's kart sheets are 8-bit indices with their red palette made at the
# same time. recolor.py then classifies the CSM1 entries for runtime palettes.
demos/gokart/assets/kart.t8.raw: demos/gokart/assets/kart.t8.png tools/png2raw.py
	@echo "  PNG2RAW $@ (T8)"
	$(Q)$(PYTHON) tools/png2raw.py --t8 --clut demos/gokart/assets/kart_red.clut.raw $< $@
demos/gokart/assets/hero.t8.raw: demos/gokart/assets/hero.t8.png tools/png2raw.py
	@echo "  PNG2RAW $@ (T8)"
	$(Q)$(PYTHON) tools/png2raw.py --t8 --clut demos/gokart/assets/hero_red.clut.raw $< $@
demos/gokart/assets/%.mask.raw: demos/gokart/assets/%_red.clut.raw tools/recolor.py tools/png2raw.py
	@echo "  RECOLOR $@ (mask)"
	$(Q)$(PYTHON) tools/recolor.py --mask $< $@
# The cover fills the screen with a sky: it needs the dither.
demos/gokart/assets/cover.16.raw: demos/gokart/assets/cover.16.png tools/png2raw.py
	@echo "  PNG2RAW $@ (CT16, dithered)"
	$(Q)$(PYTHON) tools/png2raw.py --ct16 --dither $< $@
%.raw: %.png tools/png2raw.py
	@echo "  PNG2RAW $@"
	$(Q)$(PYTHON) tools/png2raw.py $< $@

# IOP modules from the ps2sdk copy, for the iop package (kept: make would
# delete them as intermediates after each build).
.SECONDARY: $(IRX_FILES)
lib/iop/%.irx: $(PS2DEV)/ps2sdk/iop/irx/%.irx
	@echo "  IRX     $@"
	$(Q)cp $< $@

# Run the test suite in PCSX2 (headless). TIMEOUT is in seconds.
TIMEOUT ?= 120
PS2TEST = PS2GO_PCSX2_DIR=$(PCSX2_DIR) $(PYTHON) tools/pcsx2/ps2test.py --timeout $(TIMEOUT)
check: $(BUILD)/tests.elf
	$(PS2TEST) $<

# A stripped copy of a program, for a disc or a memory card: the debug
# information is most of the file and the console does not read it.
# build/<name>.elf keeps its symbols, which the harness resolves addresses
# with. The ps2sdk strip runs in the image unless one is on PATH.
STRIP ?= $(if $(shell command -v mips64r5900el-ps2-elf-strip 2>/dev/null),mips64r5900el-ps2-elf-strip,$(DOCKER) mips64r5900el-ps2-elf-strip)
$(BUILD)/%.strip.elf: $(BUILD)/%.elf
	@echo "  STRIP   $@"
	$(Q)cp $< $@
	$(Q)$(STRIP) --strip-debug $@
strip-%: $(BUILD)/%.strip.elf ;

# Disc images of the demos, and a boot of two of them from the disc in PCSX2
# (the BIOS reads SYSTEM.CNF and loads the ELF through the CD driver). The
# disc carries the stripped ELF.
$(BUILD)/%.iso: $(BUILD)/%.strip.elf tools/mkiso.py
	@echo "  MKISO   $@"
	$(Q)$(PYTHON) tools/mkiso.py -n $(call iso_name,$*) -v $* $@ $<
iso-%: $(BUILD)/%.iso ;
.SECONDARY: $(patsubst %,$(BUILD)/%.strip.elf,$(DEMOS))
iso: $(patsubst %,$(BUILD)/%.iso,$(DEMOS))
check-iso: $(BUILD)/flappygopher.iso $(BUILD)/cube.iso
	$(PS2TEST) --until 'Game start' --timeout 60 --elf $(BUILD)/flappygopher.elf $(BUILD)/flappygopher.iso
	$(PS2TEST) --until 'Cube start' --timeout 60 --elf $(BUILD)/cube.elf $(BUILD)/cube.iso

# Network checks in PCSX2 with the emulated ethernet (DEV9 through PCSX2's
# Sockets backend; the harness runs echo, HTTP and image servers on this
# machine as host.ps2go). The demos are booted until they are on the
# network; the HTTP client then needs the internet, so only its lease is
# checked.
check-net: $(BUILD)/net.elf $(BUILD)/httpclient.elf $(BUILD)/httpserver.elf $(BUILD)/imagestream.elf $(BUILD)/netping.elf $(BUILD)/gokart.elf $(BUILD)/gokart-server
	$(PS2TEST) --net $(BUILD)/net.elf
	$(PS2TEST) --net --until 'Network up' --timeout 60 $(BUILD)/httpclient.elf
	$(PS2TEST) --net --until 'Listening on' --timeout 60 $(BUILD)/httpserver.elf
	$(PS2TEST) --net --until 'image 3' --timeout 90 $(BUILD)/imagestream.elf
	$(PS2TEST) --net --until 'ping 3:' --timeout 90 $(BUILD)/netping.elf
	$(PS2TEST) --net --visual tests/visual/gokart-net.steps --shots-dir $(BUILD)/visual $(BUILD)/gokart.elf

# The GoKart server, a normal Go program for the host.
$(BUILD)/gokart-server: server/*.go lib/gokart/*.go lib/gokart/proto/*.go
	go build -o $@ ./server

# Prove the harness itself: each control must produce its verdict.
check-harness: $(patsubst %,$(BUILD)/%.elf,$(CONTROLS)) $(BUILD)/tests.elf $(BUILD)/flappygopher.elf $(BUILD)/gokart.elf
	$(PS2TEST) --expect FAIL    $(BUILD)/fail.elf
	$(PS2TEST) --expect TIMEOUT --timeout 20 $(BUILD)/hang.elf
	$(PS2TEST) --expect CRASH   $(BUILD)/crash.elf
	$(PS2TEST) --expect CRASH   $(BUILD)/panic.elf
	$(PS2TEST) --expect CRASH   $(BUILD)/deadlock.elf
	$(PS2TEST) --expect CRASH   $(BUILD)/gopanic.elf
	$(PS2TEST) --expect CRASH --detail 'goroutine stack overflow' $(BUILD)/stackoverflow.elf
	$(PS2TEST) --expect PASS    $(BUILD)/tests.elf
	$(PS2TEST) --until 'Game start' --timeout 30 $(BUILD)/flappygopher.elf
	$(PS2TEST) --until 'screen 0 ready' --timeout 60 $(BUILD)/gokart.elf

# Visual checks: PCSX2 renders (software renderer), the harness presses
# buttons and takes screenshots as tests/visual/<demo>.steps says, and
# compares them with the reference images next to it. The captures land in
# build/visual (with a .diff.png for a mismatch). `make visual-refs` rewrites
# the references after an intended change: eyeball them before committing.
VISUAL = flappygopher blend cube gokart
check-visual: $(patsubst %,$(BUILD)/%.elf,$(VISUAL))
	$(foreach d,$(VISUAL),$(PS2TEST) --visual tests/visual/$d.steps --shots-dir $(BUILD)/visual $(BUILD)/$d.elf &&) true
	$(PS2TEST) --visual tests/visual/gokart-versus.steps --shots-dir $(BUILD)/visual $(BUILD)/gokart.elf
	$(PS2TEST) --visual tests/visual/gokart-names.steps --timeout 600 --shots-dir $(BUILD)/visual $(BUILD)/gokart.elf
	$(PS2TEST) --visual tests/visual/gokart-campaign.steps --timeout 600 --shots-dir $(BUILD)/visual $(BUILD)/gokart.elf
visual-refs: $(patsubst %,$(BUILD)/%.elf,$(VISUAL)) $(BUILD)/gokart-server
	$(foreach d,$(VISUAL),$(PS2TEST) --visual tests/visual/$d.steps --update --shots-dir $(BUILD)/visual $(BUILD)/$d.elf &&) true
	$(PS2TEST) --visual tests/visual/gokart-versus.steps --update --shots-dir $(BUILD)/visual $(BUILD)/gokart.elf
	$(PS2TEST) --visual tests/visual/gokart-names.steps --timeout 600 --update --shots-dir $(BUILD)/visual $(BUILD)/gokart.elf
	$(PS2TEST) --visual tests/visual/gokart-campaign.steps --timeout 600 --update --shots-dir $(BUILD)/visual $(BUILD)/gokart.elf
	$(PS2TEST) --net --visual tests/visual/gokart-net.steps --update --shots-dir $(BUILD)/visual $(BUILD)/gokart.elf

# One screenshot of any ELF, in build/visual, taken when the guest prints AT
# (or after 3 seconds).
screenshot-%: $(BUILD)/%.elf
	$(PS2TEST) --screenshot $(BUILD)/visual/$*.png $(if $(AT),--until '$(AT)') $<

# Go's own testing package on the PS2: `tinygo test` builds the test binary
# and runs it in PCSX2 through the harness (the target's emulator). The
# second run must fail (it includes a failing test).
check-gotest:
	$(TINYGO_ENV) $(TINYGO) test $(TINYGO_FLAGS) ./tests/gotest
	! $(TINYGO_ENV) $(TINYGO) test $(TINYGO_FLAGS) -tags ps2fail ./tests/gotest

# Run any ELF for TIMEOUT seconds and stream its serial output.
run-%: $(BUILD)/%.elf
	$(PS2TEST) --run $<

shell:
	docker run --rm -it --user=$(shell id -u):$(shell id -g) -v $(CURDIR):/src -w /src $(IMAGE)

clean:
	rm -rf $(BUILD)
