#!/bin/sh
# Sprite sheets for gokart from the source PNGs (not in git): mkassets.sh SRC_DIR
set -e
src=${1:?source directory}
out=$(dirname "$0")/assets
mk="python3 $(dirname "$0")/../../tools/mksheet.py"
tmp=$(mktemp -d)
for c in red green yellow orange pink; do
	$mk --frames 3 --cell 128x128 "$src/kart-$c.png" "$out/kart_$c.png"
done
for i in question boost rocket oil shield; do
	$mk --cell 64x64 --align center "$src/item-$i.png" "$tmp/$i.png"
done
$mk --pack "$out/items.png" "$tmp/question.png" "$tmp/boost.png" "$tmp/rocket.png" "$tmp/oil.png" "$tmp/shield.png"
for s in pine tree rocks board; do
	$mk --cell 128x128 "$src/roadside-$s.png" "$tmp/$s.png"
done
$mk --pack "$out/scenery.png" "$tmp/pine.png" "$tmp/tree.png" "$tmp/rocks.png" "$tmp/board.png"
$mk --cell 256x128 "$src/roadside-finish.png" "$out/finish.png"
$mk --opaque --crop 0,0,0,66 --cell 512x160 "$src/backdrop.png" "$out/backdrop.png"
$mk --frames 3 --cell 64x128 "$src/lamps.png" "$out/lamps.png"
$mk --cell 128x128 "$src/gopher-trophy.png" "$out/trophy.png"
for b in go 2 3 4 final finish; do
	$mk --cell 256x96 --align center "$src/lap-$b.png" "$tmp/lap-$b.png"
done
$mk --pack "$tmp/row1.png" "$tmp/lap-go.png" "$tmp/lap-2.png" "$tmp/lap-3.png"
$mk --pack "$tmp/row2.png" "$tmp/lap-4.png" "$tmp/lap-final.png" "$tmp/lap-finish.png"
$mk --stack "$out/banners.png" "$tmp/row1.png" "$tmp/row2.png"
rm -rf "$tmp"
