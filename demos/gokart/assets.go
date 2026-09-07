package main

import _ "embed"

// Sprite sheets (raw, 16-byte aligned for the GS DMA; *.16 are CT16, the
// rest CT32 with smooth alpha), made from the PNGs next to them by
// tools/png2raw.py (make); the PNGs come from mkassets.sh.
var (
	//go:align 16
	//go:embed assets/kart_red.16.raw
	texKartRed []byte
	//go:align 16
	//go:embed assets/kart_green.16.raw
	texKartGreen []byte
	//go:align 16
	//go:embed assets/kart_yellow.16.raw
	texKartYellow []byte
	//go:align 16
	//go:embed assets/kart_orange.16.raw
	texKartOrange []byte
	//go:align 16
	//go:embed assets/kart_pink.16.raw
	texKartPink []byte
	//go:align 16
	//go:embed assets/hero_red.raw
	texHeroRed []byte
	//go:align 16
	//go:embed assets/hero_green.raw
	texHeroGreen []byte
	//go:align 16
	//go:embed assets/hero_yellow.raw
	texHeroYellow []byte
	//go:align 16
	//go:embed assets/hero_orange.raw
	texHeroOrange []byte
	//go:align 16
	//go:embed assets/hero_pink.raw
	texHeroPink []byte
	//go:align 16
	//go:embed assets/scenery.16.raw
	texScenery []byte
	//go:align 16
	//go:embed assets/finish.16.raw
	texFinish []byte
	//go:align 16
	//go:embed assets/backdrop.16.raw
	texBackdrop []byte
	//go:align 16
	//go:embed assets/lamps.16.raw
	texLamps []byte
	//go:align 16
	//go:embed assets/banners.16.raw
	texBanners []byte
	//go:align 16
	//go:embed assets/items.raw
	texItems []byte
	//go:align 16
	//go:embed assets/road_items.16.raw
	texRoadItems []byte
)

const (
	kartFrames = 3   // straight, slight turn, hard turn (turning left; mirrored for right)
	kartCell   = 128 // pixels per frame in the kart sheets (the other karts)
	heroCell   = 256 // pixels per frame in the hero sheets (the player's kart)
)

// The kart sheets by color, opponent and hero size.
var (
	kartSheets = [...][]byte{texKartRed, texKartGreen, texKartYellow, texKartOrange, texKartPink}
	heroSheets = [...][]byte{texHeroRed, texHeroGreen, texHeroYellow, texHeroOrange, texHeroPink}
)

// Sheet sizes in pixels.
const (
	sceneryCell = 128
	finishW     = 512
	finishH     = 256
	backdropW   = 512
	backdropH   = 160
	lampW       = 128 // lamps sheet: off, red, yellow, green
	lampFrames  = 4
	lampH       = 256
	lampScreenW = 80  // on screen, pixels
	bannerW     = 256 // banners sheet, 3 per row: GO!, LAP 2, LAP 3 / LAP 4, FINAL LAP, FINISH
	bannerH     = 96
	bannerCols  = 3
	bannerRows  = 2
	itemCell    = 64  // items sheet: box, boost, missile, oil, shield (HUD icons, the shield)
	roadCell    = 128 // road items sheet: box, missile, oil
)
