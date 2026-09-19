#!/bin/sh
# Sprite sheets for gokart from the source PNGs (not in git): mkassets.sh SRC_DIR
set -e
src=${1:?source directory}
out=$(dirname "$0")/assets
mk="python3 $(dirname "$0")/../../tools/mksheet.py"
png2raw="python3 $(dirname "$0")/../../tools/png2raw.py"
recolor="python3 $(dirname "$0")/../../tools/recolor.py"
tmp=$(mktemp -d)
for s in kart hero; do
	case $s in
	kart) cell=128 ;;
	hero) cell=160 ;;
	esac
	$mk --frames 3 --cell ${cell}x${cell} "$src/kart-red.png" "$out/$s.t8.png"
	$png2raw --t8 --clut "$out/${s}_red.clut.raw" "$out/$s.t8.png" "$out/$s.t8.raw"
	for c in green yellow orange pink blue purple white; do
		$recolor "$src/kart-red.png" "$src/kart-$c.png" "$out/${s}_red.clut.raw" "$out/${s}_${c}.clut.raw"
	done
done
icons="question boost rocket oil shield lightning star reverse-missile bomb ink ghost fakebox coin bullet"
for i in $icons; do
	$mk --cell 64x64 --align center "$src/item-$i.png" "$tmp/$i.png"
done
$mk --pack "$out/items.png" $(for i in $icons; do echo "$tmp/$i.png"; done)
for i in question rocket-back oil bomb fakebox rocket-front; do
	$mk --cell 128x128 --align center "$src/item-$i.png" "$tmp/big-$i.png"
done
$mk --pack "$out/road_items.16.png" "$tmp/big-question.png" "$tmp/big-rocket-back.png" "$tmp/big-oil.png" "$tmp/big-bomb.png" "$tmp/big-fakebox.png" "$tmp/big-rocket-front.png"
$mk --frames 3 --cell 128x128 --align center "$src/explosion-frames.png" "$out/explosion.16.png"
$mk --cell 256x256 --align center "$src/inksplat.png" "$out/inksplat.16.png"
for s in pine tree rocks board; do
	$mk --cell 128x128 "$src/roadside-$s.png" "$tmp/$s.png"
done
$mk --cell 128x128 --crop 0,0,1180,0 "$src/construction.png" "$tmp/cone.png"
$mk --cell 128x128 --crop 600,0,0,0 "$src/construction.png" "$tmp/barrier.png"
$mk --pack "$out/scenery.16.png" "$tmp/pine.png" "$tmp/tree.png" "$tmp/rocks.png" "$tmp/board.png" "$tmp/cone.png" "$tmp/barrier.png"
# The city at night: the day's trees again, darkened, its own street
# furniture, and the lamp last (kindLamp).
for s in streetlamp roadblock billboard; do
	$mk --cell 128x128 "$src/city-$s.png" "$tmp/$s.png"
done
# The block is wide and driven right past: it gets two cells.
$mk --cell 256x128 "$src/city-roadblock.png" "$tmp/roadblock.png"
for s in pine tree; do
	$mk --cell 128x128 --tint 0.20,0.24,0.40 "$src/roadside-$s.png" "$tmp/night-$s.png"
done
$mk --cell 128x128 --crop 0,0,1180,0 --tint 0.5,0.5,0.62 "$src/construction.png" "$tmp/night-cone.png"
$mk --cell 128x128 --crop 600,0,0,0 --tint 0.5,0.5,0.62 "$src/construction.png" "$tmp/night-barrier.png"
$mk --pack "$out/scenery_city.16.png" "$tmp/night-pine.png" "$tmp/night-tree.png" "$tmp/roadblock.png" "$tmp/billboard.png" "$tmp/night-cone.png" "$tmp/night-barrier.png" "$tmp/streetlamp.png"
$mk --cell 128x128 "$src/cactus.png" "$tmp/cactus.png"
$mk --cell 128x128 "$src/boulder.png" "$tmp/boulder.png"
$mk --pack "$out/scenery_desert.16.png" "$tmp/cactus.png" "$tmp/cactus.png" "$tmp/boulder.png" "$tmp/board.png" "$tmp/cone.png" "$tmp/barrier.png"
$mk --cell 256x256 --align center "$src/dirt.png" "$out/dirt.16.png"
$mk --cell 512x256 "$src/roadside-finish.png" "$out/finish.16.png"
$mk --opaque --crop 0,0,0,66 --cell 512x160 "$src/backdrop.png" "$out/backdrop.16.png"
$mk --opaque --crop 0,0,0,76 --cell 512x160 "$src/backdrop-desert.png" "$out/backdrop_desert.16.png"
$mk --opaque --crop 0,0,0,58 --cell 512x160 "$src/backdrop-city.png" "$out/backdrop_city.16.png"
$mk --frames 4 --cell 96x192 --composite "$src/lamps.png" "$out/lamps.16.png"
$mk --cell 128x128 "$src/gopher-trophy.png" "$out/trophy.png"
$mk --cell 192x192 "$src/bullet.png" "$out/bullet.png"
$mk --opaque --cell 640x448 "$src/cover.png" "$out/cover.png"
$mk --opaque --cell 640x448 "$src/menubg.png" "$out/menubg.png"
$mk --cell 1024x384 --align center "$src/logo.png" "$out/logo.png"
$mk --cell 256x96 --align center "$src/logo.png" "$out/logo_small.png"
for b in go 2 3 4 final finish; do
	$mk --cell 256x96 --align center "$src/lap-$b.png" "$tmp/lap-$b.png"
done
$mk --pack "$tmp/row1.png" "$tmp/lap-go.png" "$tmp/lap-2.png" "$tmp/lap-3.png"
$mk --pack "$tmp/row2.png" "$tmp/lap-4.png" "$tmp/lap-final.png" "$tmp/lap-finish.png"
$mk --stack "$out/banners.16.png" "$tmp/row1.png" "$tmp/row2.png"
rm -rf "$tmp"
