package main

import (
	_ "embed"

	"ps2go/lib/gokart"
)

// Sprite sheets and CSM1 palettes, made from the PNGs by mkassets.sh.
var (
	//go:align 16
	//go:embed assets/kart.t8.raw
	texKart []byte
	//go:align 16
	//go:embed assets/hero.t8.raw
	texHero []byte
	//go:align 16
	//go:embed assets/kart_red.clut.raw
	kartRed []byte
	//go:align 16
	//go:embed assets/kart_green.clut.raw
	kartGreen []byte
	//go:align 16
	//go:embed assets/kart_yellow.clut.raw
	kartYellow []byte
	//go:align 16
	//go:embed assets/kart_orange.clut.raw
	kartOrange []byte
	//go:align 16
	//go:embed assets/kart_pink.clut.raw
	kartPink []byte
	//go:align 16
	//go:embed assets/kart_blue.clut.raw
	kartBlue []byte
	//go:align 16
	//go:embed assets/kart_purple.clut.raw
	kartPurple []byte
	//go:align 16
	//go:embed assets/kart_white.clut.raw
	kartWhite []byte
	//go:align 16
	//go:embed assets/hero_red.clut.raw
	heroRed []byte
	//go:align 16
	//go:embed assets/hero_green.clut.raw
	heroGreen []byte
	//go:align 16
	//go:embed assets/hero_yellow.clut.raw
	heroYellow []byte
	//go:align 16
	//go:embed assets/hero_orange.clut.raw
	heroOrange []byte
	//go:align 16
	//go:embed assets/hero_pink.clut.raw
	heroPink []byte
	//go:align 16
	//go:embed assets/hero_blue.clut.raw
	heroBlue []byte
	//go:align 16
	//go:embed assets/hero_purple.clut.raw
	heroPurple []byte
	//go:align 16
	//go:embed assets/hero_white.clut.raw
	heroWhite []byte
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

// The kart palettes by color (gokart.ColorNames).
var (
	kartPalettes = [gokart.Colors][]byte{kartRed, kartGreen, kartYellow, kartOrange, kartPink, kartBlue, kartPurple, kartWhite}
	heroPalettes = [gokart.Colors][]byte{heroRed, heroGreen, heroYellow, heroOrange, heroPink, heroBlue, heroPurple, heroWhite}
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
