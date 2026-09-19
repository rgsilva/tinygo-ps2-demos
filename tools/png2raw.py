#!/usr/bin/env python3
"""Convert a PNG to a raw GS texture (CT32: R8 G8 B8 A8 per pixel, or with
--ct16 CT16: RGBA 5551, alpha set for PNG alpha >= 128).

The GS alpha scale is 0..0x80 (0x80 = opaque), so the PNG's 0..255 alpha is
halved; an RGB PNG gets 0x80 everywhere. 8-bit RGB/RGBA, non-interlaced.

--dither spreads the rounding error of the 5-bit CT16 channels over a 4x4
pattern, which a smooth gradient needs (a sky bands without it); art of
flat colors does not.

--t8 writes one index byte per pixel to out.raw and a CSM1-swizzled CT32
palette to the path given by --clut.

Usage: png2raw.py [--ct16] [--dither] in.png out.raw
       png2raw.py --t8 --clut out.clut.raw in.png out.t8.raw
"""
import collections, struct, sys, zlib


def decode(data):
    if data[:8] != b"\x89PNG\r\n\x1a\n":
        raise SystemExit("not a PNG")
    pos, idat, hdr = 8, [], None
    while pos < len(data):
        length, kind = struct.unpack(">I4s", data[pos:pos + 8])
        body = data[pos + 8:pos + 8 + length]
        pos += 12 + length
        if kind == b"IHDR":
            hdr = struct.unpack(">IIBBBBB", body)
        elif kind == b"IDAT":
            idat.append(body)
        elif kind == b"IEND":
            break
    w, h, depth, ctype, _, _, interlace = hdr
    if depth != 8 or ctype not in (2, 6) or interlace:
        raise SystemExit("only 8-bit RGB/RGBA non-interlaced PNGs (got depth %d type %d interlace %d)" % (depth, ctype, interlace))
    bpp = 3 if ctype == 2 else 4
    raw = zlib.decompress(b"".join(idat))
    stride = w * bpp
    prev = bytearray(stride)
    out = bytearray()
    p = 0
    for _ in range(h):
        f = raw[p]
        line = bytearray(raw[p + 1:p + 1 + stride])
        p += 1 + stride
        for i in range(stride):
            a = line[i - bpp] if i >= bpp else 0
            b = prev[i]
            c = prev[i - bpp] if i >= bpp else 0
            if f == 1:
                line[i] = (line[i] + a) & 255
            elif f == 2:
                line[i] = (line[i] + b) & 255
            elif f == 3:
                line[i] = (line[i] + (a + b) // 2) & 255
            elif f == 4:
                q = a + b - c
                pa, pb, pc = abs(q - a), abs(q - b), abs(q - c)
                pred = a if pa <= pb and pa <= pc else (b if pb <= pc else c)
                line[i] = (line[i] + pred) & 255
        out += line
        prev = line
    return w, h, bpp, bytes(out)


# The 4x4 ordered dither pattern, in eighths of a 5-bit step.
BAYER = [[0, 8, 2, 10], [12, 4, 14, 6], [3, 11, 1, 9], [15, 7, 13, 5]]


def csm1_swizzle(entries):
    """Return 256 CT32 entries in the GS CSM1 storage order."""
    out = list(entries)
    for base in range(0, 256, 32):
        out[base + 8:base + 24] = entries[base + 16:base + 24] + entries[base + 8:base + 16]
    return out


def median_cut(colors, count):
    """Make count RGBA representatives from a {color: pixel count} map."""
    boxes = [list(colors.items())]
    while len(boxes) < count:
        best, axis, spread = -1, 0, 0
        for i, box in enumerate(boxes):
            if len(box) < 2:
                continue
            ranges = [max(c[0][n] for c in box) - min(c[0][n] for c in box) for n in range(4)]
            a = max(range(4), key=lambda n: ranges[n])
            if ranges[a] > spread:
                best, axis, spread = i, a, ranges[a]
        if best < 0:
            break
        box = sorted(boxes.pop(best), key=lambda c: c[0][axis])
        half, total = sum(n for _, n in box) / 2, 0
        cut = 1
        for cut, (_, n) in enumerate(box, 1):
            total += n
            if total >= half:
                break
        cut = min(max(cut, 1), len(box) - 1)
        boxes.extend((box[:cut], box[cut:]))
    palette = []
    for box in boxes:
        total = sum(n for _, n in box)
        palette.append(tuple(sum(c[k] * n for c, n in box) // total for k in range(4)))
    return palette


def t8(px, bpp):
    pixels = []
    for i in range(len(px) // bpp):
        r, g, b = px[i * bpp:i * bpp + 3]
        a = (px[i * bpp + 3] + 1) // 2 if bpp == 4 else 0x80
        pixels.append((r, g, b, a) if a else (0, 0, 0, 0))
    colors = collections.Counter(pixels)
    colors.pop((0, 0, 0, 0), None)
    palette = [(0, 0, 0, 0)] + median_cut(colors, 255)
    palette += [(0, 0, 0, 0)] * (256 - len(palette))
    indices = bytearray(len(pixels))
    for i, p in enumerate(pixels):
        if p[3] == 0:
            continue
        indices[i] = min(range(1, len(palette)), key=lambda j: (p[0] - palette[j][0]) ** 2 + (p[1] - palette[j][1]) ** 2 + (p[2] - palette[j][2]) ** 2 + 4 * (p[3] - palette[j][3]) ** 2)
    return indices, palette


def main():
    args = sys.argv[1:]
    ct16 = "--ct16" in args
    dither = "--dither" in args
    indexed = "--t8" in args
    clut = None
    if "--clut" in args:
        n = args.index("--clut")
        try:
            clut = args[n + 1]
        except IndexError:
            raise SystemExit("--clut needs a path")
        del args[n:n + 2]
    args = [a for a in args if not a.startswith("--")]
    src, dst = args
    w, h, bpp, px = decode(open(src, "rb").read())
    if indexed:
        if not clut:
            raise SystemExit("--t8 needs --clut")
        out, palette = t8(px, bpp)
        while len(out) & 15:
            out.append(0)
        raw = bytearray()
        for r, g, b, a in csm1_swizzle(palette):
            raw += bytes((r, g, b, a))
        open(clut, "wb").write(raw)
    elif ct16:
        out = bytearray(w * h * 2)
        for i in range(w * h):
            d = BAYER[i // w % 4][i % w % 4] // 2 if dither else 0
            r, g, b = (min(255, px[i * bpp + c] + d) >> 3 for c in range(3))
            a = 1 if bpp == 3 or px[i * bpp + 3] >= 128 else 0
            v = r | g << 5 | b << 10 | a << 15
            out[i * 2], out[i * 2 + 1] = v & 0xFF, v >> 8
    else:
        out = bytearray(w * h * 4)
        for i in range(w * h):
            r, g, b = px[i * bpp], px[i * bpp + 1], px[i * bpp + 2]
            a = (px[i * bpp + 3] + 1) // 2 if bpp == 4 else 0x80
            out[i * 4:i * 4 + 4] = bytes((r, g, b, a))
    open(dst, "wb").write(out)


if __name__ == "__main__":
    main()
