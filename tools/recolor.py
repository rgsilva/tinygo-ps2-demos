#!/usr/bin/env python3
"""Recolour a CSM1 CT32 palette from matching red and target kart art.

Usage: recolor.py base.png target.png base.clut.raw out.clut.raw
       recolor.py --mask base.clut.raw out.mask.raw

Needs ps2go's tools/ (png2raw.py) on PYTHONPATH.

--mask classifies the CSM1 entries: 1 is red kart paint and 2 is the
light-blue gopher. Regenerate the masks after png2raw has made the red
palettes; mkassets.sh does this for the tracked GoKart assets.
"""
import colorsys
import statistics
import sys

from png2raw import csm1_swizzle, decode


def rgba(path):
    _, _, bpp, raw = decode(open(path, "rb").read())
    return [(raw[i], raw[i + 1], raw[i + 2], (raw[i + 3] + 1) // 2 if bpp == 4 else 0x80) for i in range(0, len(raw), bpp)]


def hls(c):
    h, l, s = colorsys.rgb_to_hls(c[0] / 255, c[1] / 255, c[2] / 255)
    return h, l, s


def red_paint(c):
    h, _, s = hls(c)
    return c[3] and s >= 0.35 and (h < 0.08 or h > 0.94)


def gopher(c):
    h, _, s = hls(c)
    return c[3] and s >= 0.35 and 0.50 <= h <= 0.60


def unswizzle(entries):
    out = list(entries)
    for base in range(0, 256, 32):
        out[base + 8:base + 24] = entries[base + 16:base + 24] + entries[base + 8:base + 16]
    return out


def main():
    if len(sys.argv) == 4 and sys.argv[1] == "--mask":
        src, dst = sys.argv[2:]
        raw = open(src, "rb").read()
        if len(raw) != 1024:
            raise SystemExit("palette must be 1024 bytes")
        mask = bytearray()
        for i in range(0, 1024, 4):
            p = tuple(raw[i:i + 4])
            mask.append(1 if red_paint(p) else 2 if gopher(p) else 0)
        open(dst, "wb").write(mask)
        return
    if len(sys.argv) != 5:
        raise SystemExit(__doc__)
    base, target, src, dst = sys.argv[1:]
    a, b = rgba(base), rgba(target)
    sample = [hls(q) for p, q in zip(a, b) if red_paint(p) and q[3]]
    if not sample:
        raise SystemExit("no matching paint pixels")
    hue = statistics.median(q[0] for q in sample)
    light = statistics.median(q[1] for q in sample)
    sat = statistics.median(q[2] for q in sample)
    red = [hls(p) for p in a if red_paint(p)]
    red_light = statistics.median(q[1] for q in red)
    red_sat = statistics.median(q[2] for q in red)
    raw = open(src, "rb").read()
    if len(raw) != 1024:
        raise SystemExit("palette must be 1024 bytes")
    entries = unswizzle([tuple(raw[i:i + 4]) for i in range(0, 1024, 4)])
    out = []
    for p in entries:
        if red_paint(p):
            _, l, s = hls(p)
            l = min(1, l * light / red_light)
            s = min(1, s * sat / red_sat)
            r, g, b = colorsys.hls_to_rgb(hue, l, s)
            p = (round(r * 255), round(g * 255), round(b * 255), p[3])
        out.append(p)
    data = bytearray()
    for p in csm1_swizzle(out):
        data += bytes(p)
    open(dst, "wb").write(data)


if __name__ == "__main__":
    main()
