package main

import (
	_ "embed"

	"ps2go/lib/gokart"
)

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
	//go:embed assets/kart_blue.16.raw
	texKartBlue []byte
	//go:align 16
	//go:embed assets/kart_purple.16.raw
	texKartPurple []byte
	//go:align 16
	//go:embed assets/kart_white.16.raw
	texKartWhite []byte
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
	//go:embed assets/hero_blue.raw
	texHeroBlue []byte
	//go:align 16
	//go:embed assets/hero_purple.raw
	texHeroPurple []byte
	//go:align 16
	//go:embed assets/hero_white.raw
	texHeroWhite []byte
	//go:align 16
	//go:embed assets/scenery.16.raw
	texScenery []byte
	//go:align 16
	//go:embed assets/scenery_desert.16.raw
	texSceneryDesert []byte
	//go:align 16
	//go:embed assets/finish.16.raw
	texFinish []byte
	//go:align 16
	//go:embed assets/backdrop.16.raw
	texBackdrop []byte
	//go:align 16
	//go:embed assets/backdrop_desert.16.raw
	texBackdropDesert []byte
	//go:align 16
	//go:embed assets/backdrop_city.16.raw
	texBackdropCity []byte
	//go:align 16
	//go:embed assets/scenery_city.16.raw
	texSceneryCity []byte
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
	//go:align 16
	//go:embed assets/explosion.16.raw
	texExplosion []byte
	//go:align 16
	//go:embed assets/inksplat.16.raw
	texInk []byte
	//go:align 16
	//go:embed assets/dirt.16.raw
	texDirt []byte
	//go:align 16
	//go:embed assets/bullet.raw
	texBullet []byte
	//go:align 16
	//go:embed assets/trophy.16.raw
	texTrophy []byte
	//go:align 16
	//go:embed assets/cover.16.raw
	texCover []byte
	//go:align 16
	//go:embed assets/menubg.raw
	texMenu []byte
	//go:align 16
	//go:embed assets/logo.raw
	texLogo []byte
	//go:align 16
	//go:embed assets/logo_small.raw
	texLogoSmall []byte
)

const (
	kartFrames = 3   // straight, slight turn, hard turn (turning left; mirrored for right)
	kartCell   = 128 // pixels per frame in the kart sheets (the other karts)
	heroCell   = 160 // pixels per frame in the hero sheets (the player's kart)
)

// The kart sheets by color (gokart.ColorNames), opponent and hero size;
// a split view draws its player from the opponent sheets.
var (
	kartSheets = [gokart.Colors][]byte{texKartRed, texKartGreen, texKartYellow, texKartOrange, texKartPink, texKartBlue, texKartPurple, texKartWhite}
	heroSheets = [gokart.Colors][]byte{texHeroRed, texHeroGreen, texHeroYellow, texHeroOrange, texHeroPink, texHeroBlue, texHeroPurple, texHeroWhite}
)

// Sheet sizes in pixels.
const (
	sceneryCell = 128
	finishW     = 512
	finishH     = 256
	backdropW   = 512
	backdropH   = 160
	lampW       = 96 // lamps sheet: off, red, yellow, green
	lampFrames  = 4
	lampH       = 192
	lampScreenW = 80  // on screen, pixels
	bannerW     = 256 // banners sheet, 3 per row: GO!, LAP 2, LAP 3 / LAP 4, FINAL LAP, FINISH
	bannerH     = 96
	bannerCols  = 3
	bannerRows  = 2
	itemCell    = 64 // items sheet (HUD icons, the shield): see itemCells
	itemCells   = 14
	roadCell    = 128 // road items sheet: see roadBox..
	roadCells   = 6
	explCell    = 128 // explosion sheet: flash, fireball, smoke
	explCells   = 3
	inkSize     = 256
	dirtSize    = 128
	bulletCell  = 192 // the gopher rocket, seen from behind
	trophyCell  = 160 // the gopher on the podium
)

// Cells of the items sheet.
const (
	cellBox = iota
	cellBoost
	cellMissile
	cellOil
	cellShield
	cellLightning
	cellStar
	cellRearMissile
	cellBomb
	cellInk
	cellGhost
	cellFakeBox
	cellCoin
	cellBullet
)

// Cells of the road items sheet.
const (
	roadBox         = iota
	roadMissileBack // flying away
	roadOil
	roadBomb
	roadFakeBox
	roadMissileFront // coming at the camera
)

// itemCell is the icon of each item kind.
var itemIcons = [...]int{
	gokart.ItemBoost:       cellBoost,
	gokart.ItemMissile:     cellMissile,
	gokart.ItemOil:         cellOil,
	gokart.ItemShield:      cellShield,
	gokart.ItemLightning:   cellLightning,
	gokart.ItemStar:        cellStar,
	gokart.ItemRearMissile: cellRearMissile,
	gokart.ItemBomb:        cellBomb,
	gokart.ItemInk:         cellInk,
	gokart.ItemSteal:       cellGhost,
	gokart.ItemFakeBox:     cellFakeBox,
	gokart.ItemCoin:        cellCoin,
	gokart.ItemBullet:      cellBullet,
}
