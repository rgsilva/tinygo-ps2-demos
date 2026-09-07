package main

import _ "embed"

// Sprite sheets (CT32 raw, 16-byte aligned for the GS DMA), made from the
// PNGs next to them by tools/png2raw.py (make); the PNGs come from
// mkassets.sh.
var (
	//go:align 16
	//go:embed assets/kart_red.raw
	texKartRed []byte
	//go:align 16
	//go:embed assets/kart_green.raw
	texKartGreen []byte
	//go:align 16
	//go:embed assets/kart_yellow.raw
	texKartYellow []byte
	//go:align 16
	//go:embed assets/kart_orange.raw
	texKartOrange []byte
	//go:align 16
	//go:embed assets/kart_pink.raw
	texKartPink []byte
	//go:align 16
	//go:embed assets/scenery.raw
	texScenery []byte
	//go:align 16
	//go:embed assets/finish.raw
	texFinish []byte
	//go:align 16
	//go:embed assets/backdrop.raw
	texBackdrop []byte
	//go:align 16
	//go:embed assets/lamps.raw
	texLamps []byte
	//go:align 16
	//go:embed assets/banners.raw
	texBanners []byte
)

const (
	kartFrames = 3   // straight, slight turn, hard turn (turning left; mirrored for right)
	kartCell   = 128 // pixels per frame in the kart sheets
)

// Sheet sizes in pixels.
const (
	sceneryCell = 128
	finishW     = 256
	finishH     = 128
	backdropW   = 512
	backdropH   = 160
	lampW       = 64 // lamps sheet: off, red, green
	lampH       = 128
	bannerW     = 256 // banners sheet, 3 per row: GO!, LAP 2, LAP 3 / LAP 4, FINAL LAP, FINISH
	bannerH     = 96
	bannerCols  = 3
	bannerRows  = 2
)
