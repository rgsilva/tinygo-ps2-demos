# TinyGo PlayStation 2 demos.
#
# `tinygo build -target ps2` does it all: the custom TinyGo compiles the Go
# code to a MIPS N32 object and links it with the ps2sdk gcc (targets/ps2.json
# in the fork names the linker, the SDK paths through $PS2DEV, and the linker
# script targets/ps2.ld). The gcc runs in the ps2dev/ps2dev Docker image
# through the library's wrapper unless a native toolchain is on PATH.
#
# The packages, the build settings and the PCSX2 harness come from the ps2go
# module (github.com/rgsilva/ps2go, the version in go.mod). Its ps2.mk lists
# the local settings: PS2DEV, TINYGO, IMAGE and PCSX2_DIR go in config.mk
# (gitignored) or on the command line. Use V=1 for verbose output.

PS2GO ?= $(shell go mod download github.com/rgsilva/ps2go && go list -m -f '{{.Dir}}' github.com/rgsilva/ps2go)
include $(PS2GO)/ps2.mk

# ---------------------------------------------------------------------------
# Demos: each demo is a directory under demos/ with a Go main package.
# Assets are embedded (go:embed). `make <name>` builds build/<name>.elf.
# ---------------------------------------------------------------------------

DEMOS = flappygopher blend cube httpclient httpserver imagestream gokart netping

# Per-program knobs: <name>_TINYGO_FLAGS and <name>_LIBC_HEAP. Libraries are
# declared by the packages that use them (#cgo LDFLAGS lines).
flappygopher_TINYGO_FLAGS =

# EE memory map, decided at link time (32 MB of RAM, the first 1 MB is
# the kernel's): program | libc heap | Go heap | stack. The libc heap (gsKit
# structures, C mallocs) is LIBC_HEAP bytes after the program, capped there by
# crt0/SetupHeap; the Go heap is everything up to the stack. Override per
# program with <name>_LIBC_HEAP.

# The test suite (tests/suite) and the harness's negative controls
# (tests/controls/*) are built like demos; `make check` runs them in PCSX2
# (tools/pcsx2/ps2test.py in ps2go).
TESTS = tests net
CONTROLS = fail hang crash panic deadlock gopanic stackoverflow

# Source directory of each program (build/<name>.elf comes from ./$(dir_<name>)).
$(foreach d,$(DEMOS),$(eval dir_$d = demos/$d))
$(foreach c,$(CONTROLS),$(eval dir_$c = tests/controls/$c))
dir_tests = tests/suite
dir_net = tests/net
# The kart's network measuring tool lives with the kart.
dir_netping = demos/gokart/netping

# Raw GS textures made from the demos' PNGs (rule below).
RAW_FILES = $(patsubst %.png,%.raw,$(wildcard demos/*/assets/*.png)) \
	$(wildcard demos/gokart/assets/kart_red.clut.raw demos/gokart/assets/hero_red.clut.raw \
	  demos/gokart/assets/*.mask.raw)

# ---------------------------------------------------------------------------
# Tools and flags
# ---------------------------------------------------------------------------

BUILD = build
# Flags and the library's version live here, so rebuild when they change.
MAKEFILES_ = Makefile go.mod go.sum $(PS2GO)/ps2.mk $(wildcard config.mk)

# Files in the module cache are not executable: the gcc wrapper runs from a
# copy in build/bin, which takes the place of $(PS2GO)/tools on PATH.
GCC_WRAPPER = $(BUILD)/bin/mips64r5900el-ps2-elf-gcc
TINYGO_ENV := $(subst PATH=$(PS2GO)/tools:,PATH=$(CURDIR)/$(BUILD)/bin:,$(TINYGO_ENV))

DOCKER = docker run --rm $(if $(MAKE_TERMOUT),-t) --user=$(shell id -u):$(shell id -g) \
         -v $(CURDIR):/src -w /src $(IMAGE)

# Bootable CD images (tools/mkiso.py in ps2go): SYSTEM.CNF plus the ELF
# under its 8.3 name, <name>_ISO_NAME or the demo's name uppercased and cut
# to 8. Burn as a single-session CD-R; a modchipped console (or PCSX2) boots
# it.
flappygopher_ISO_NAME = FLAPPY.ELF
httpclient_ISO_NAME = HTTPCLI.ELF
httpserver_ISO_NAME = HTTPSRV.ELF
imagestream_ISO_NAME = IMAGES.ELF
iso_name = $(or $($(1)_ISO_NAME),$(shell echo $(1) | tr a-z A-Z | cut -c1-8).ELF)

# ---------------------------------------------------------------------------
# Rules
# ---------------------------------------------------------------------------

.PHONY: all $(DEMOS) $(TESTS) $(CONTROLS) iso check check-iso check-net check-harness check-gotest check-visual visual-refs shell clean
.DELETE_ON_ERROR:

all: $(DEMOS) $(TESTS)

$(DEMOS) $(TESTS) $(CONTROLS): %: $(BUILD)/%.elf

$(BUILD):
	$(Q)mkdir -p $@

$(GCC_WRAPPER): $(PS2GO)/tools/mips64r5900el-ps2-elf-gcc
	$(Q)mkdir -p $(@D)
	$(Q)install -m 755 $< $@

# Programs import the library, so depend on all the sources (Go, and the C
# files cgo compiles; not the host-only server) and on the embedded IOP
# modules.
GO_SOURCES := $(shell find . $(PS2GO) \( -name '*.go' -o -name '*.c' -o -name '*.h' -o -name '*.S' -o -name '*.fnt' \) -not -path '*/build/*' -not -path './demos/gokart/server/*')
$(BUILD)/%.elf: $(GO_SOURCES) $(PS2GO_IRX) $(RAW_FILES) $(MAKEFILES_) | $(GCC_WRAPPER)
	$(call ps2go_build,$@,./$(dir_$*),$($*_TINYGO_FLAGS),$($*_LIBC_HEAP))

# Raw GS textures (CT32, alpha 0..0x80; CT16 for *.16.png) from the PNGs
# next to them. They are tracked in git; the rule keeps them current (and
# make must not delete them as intermediates).
.SECONDARY: $(RAW_FILES)
%.16.raw: %.16.png $(PS2GO)/tools/png2raw.py
	@echo "  PNG2RAW $@ (CT16)"
	$(Q)$(PNG2RAW) --ct16 $< $@
# GoKart's kart sheets are 8-bit indices with their red palette made at the
# same time. recolor.py then classifies the CSM1 entries for runtime palettes.
demos/gokart/assets/kart.t8.raw: demos/gokart/assets/kart.t8.png $(PS2GO)/tools/png2raw.py
	@echo "  PNG2RAW $@ (T8)"
	$(Q)$(PNG2RAW) --t8 --clut demos/gokart/assets/kart_red.clut.raw $< $@
demos/gokart/assets/hero.t8.raw: demos/gokart/assets/hero.t8.png $(PS2GO)/tools/png2raw.py
	@echo "  PNG2RAW $@ (T8)"
	$(Q)$(PNG2RAW) --t8 --clut demos/gokart/assets/hero_red.clut.raw $< $@
demos/gokart/assets/%.mask.raw: demos/gokart/assets/%_red.clut.raw demos/gokart/tools/recolor.py $(PS2GO)/tools/png2raw.py
	@echo "  RECOLOR $@ (mask)"
	$(Q)PYTHONPATH=$(PS2GO)/tools $(PYTHON) demos/gokart/tools/recolor.py --mask $< $@
# The cover fills the screen with a sky: it needs the dither.
demos/gokart/assets/cover.16.raw: demos/gokart/assets/cover.16.png $(PS2GO)/tools/png2raw.py
	@echo "  PNG2RAW $@ (CT16, dithered)"
	$(Q)$(PNG2RAW) --ct16 --dither $< $@
%.raw: %.png $(PS2GO)/tools/png2raw.py
	@echo "  PNG2RAW $@"
	$(Q)$(PNG2RAW) $< $@

# Run the test suite in PCSX2 (headless). TIMEOUT is in seconds.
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
$(BUILD)/%.iso: $(BUILD)/%.strip.elf $(PS2GO)/tools/mkiso.py
	@echo "  MKISO   $@"
	$(Q)$(MKISO) -n $(call iso_name,$*) -v $* $@ $<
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
# checked. netping and gokart talk to the GoKart server, started here for
# the length of their run.
WITH_SERVER = $(BUILD)/gokart-server -beacon=false > /dev/null 2>&1 & s=$$!; trap "kill $$s" EXIT;
check-net: $(BUILD)/net.elf $(BUILD)/httpclient.elf $(BUILD)/httpserver.elf $(BUILD)/imagestream.elf $(BUILD)/netping.elf $(BUILD)/gokart.elf $(BUILD)/gokart-server
	$(PS2TEST) --net $(BUILD)/net.elf
	$(PS2TEST) --net --until 'Network up' --timeout 60 $(BUILD)/httpclient.elf
	$(PS2TEST) --net --until 'Listening on' --timeout 60 $(BUILD)/httpserver.elf
	$(PS2TEST) --net --until 'image 3' --timeout 90 $(BUILD)/imagestream.elf
	$(WITH_SERVER) $(PS2TEST) --net --until 'ping 3:' --timeout 90 $(BUILD)/netping.elf
	$(WITH_SERVER) $(PS2TEST) --net --visual tests/visual/gokart-net.steps --shots-dir $(BUILD)/visual $(BUILD)/gokart.elf

# The GoKart server, a normal Go program for the host.
$(BUILD)/gokart-server: $(wildcard $(addprefix demos/gokart/,server/*.go server/*.html sim/*.go sim/proto/*.go)) | $(BUILD)
	go build -o $@ ./demos/gokart/server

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
	$(WITH_SERVER) $(PS2TEST) --net --visual tests/visual/gokart-net.steps --update --shots-dir $(BUILD)/visual $(BUILD)/gokart.elf

# One screenshot of any ELF, in build/visual, taken when the guest prints AT
# (or after 3 seconds).
screenshot-%: $(BUILD)/%.elf
	$(PS2TEST) --screenshot $(BUILD)/visual/$*.png $(if $(AT),--until '$(AT)') $<

# Go's own testing package on the PS2: `tinygo test` builds the test binary
# and runs it in PCSX2 through the harness (the target's emulator). The
# second run must fail (it includes a failing test).
check-gotest: | $(GCC_WRAPPER)
	$(TINYGO_ENV) $(TINYGO) test $(TINYGO_FLAGS) ./tests/gotest
	! $(TINYGO_ENV) $(TINYGO) test $(TINYGO_FLAGS) -tags ps2fail ./tests/gotest

# Run any ELF for TIMEOUT seconds and stream its serial output.
run-%: $(BUILD)/%.elf
	$(PS2TEST) --run $<

shell:
	docker run --rm -it --user=$(shell id -u):$(shell id -g) -v $(CURDIR):/src -w /src $(IMAGE)

clean:
	rm -rf $(BUILD)
