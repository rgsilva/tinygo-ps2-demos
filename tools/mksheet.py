#!/usr/bin/env python3
"""Make sprite sheets for the demos from large PNGs.

Cuts a source PNG into equal columns (frames), trims the transparent margin
of each frame, scales all frames by one factor so they fit a cell, and packs
them side by side into an RGBA PNG. Alpha is snapped (>= 250 opaque, <= 4
transparent), colors are averaged premultiplied, and the color of the
nearest opaque pixel is bled into transparent ones so that bilinear
sampling of a magnified edge does not mix in black. An opaque strip
(--opaque) is cropped and scaled to the cell instead.

Usage:
  mksheet.py [options] in.png out.png
    --frames N       columns to cut the source into (default 1)
    --cell WxH       cell size in the sheet (default 128x128)
    --align bottom|center   where a frame sits in its cell (default bottom)
    --opaque         no alpha: crop --crop and scale to exactly the cell;
                     the top row is flattened to its average color (a
                     backdrop's sky continues above it in that color)
    --crop L,T,R,B   pixels to drop from each edge before anything else
    --composite      every frame is frame 0 plus its own saturated pixels
                     (a lamp lit in different colors on one housing)
    --squash F       scale the height by F on top (0.5 for a sprite drawn
                     1:1 on a 224-line frame)
    --tint R,G,B     multiply the colors by these (0..1 each): a daytime
                     sprite made into its night self
  mksheet.py --pack out.png in1.png in2.png ...   put sheets side by side
  mksheet.py --stack out.png in1.png in2.png ...  put sheets one under the other
"""
import struct, sys, zlib, os

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from png2raw import decode


def read(path):
    w, h, bpp, px = decode(open(path, "rb").read())
    if bpp == 3:
        out = bytearray(w * h * 4)
        for i in range(w * h):
            out[i * 4:i * 4 + 3] = px[i * 3:i * 3 + 3]
            out[i * 4 + 3] = 255
        px = bytes(out)
    return w, h, bytearray(px)


def write(path, w, h, px):
    raw = bytearray()
    for y in range(h):
        raw.append(0)
        raw += px[y * w * 4:(y + 1) * w * 4]

    def chunk(kind, body):
        c = struct.pack(">I", len(body)) + kind + body
        return c + struct.pack(">I", zlib.crc32(kind + body) & 0xFFFFFFFF)

    data = b"\x89PNG\r\n\x1a\n"
    data += chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 6, 0, 0, 0))
    data += chunk(b"IDAT", zlib.compress(bytes(raw), 9))
    data += chunk(b"IEND", b"")
    open(path, "wb").write(data)


def crop(w, h, px, l, t, r, b):
    nw, nh = r - l, b - t
    out = bytearray(nw * nh * 4)
    for y in range(nh):
        s = ((t + y) * w + l) * 4
        out[y * nw * 4:(y + 1) * nw * 4] = px[s:s + nw * 4]
    return nw, nh, out


def bbox(w, h, px, threshold=4):
    l, t, r, b = w, h, 0, 0
    for y in range(h):
        row = px[y * w * 4 + 3:(y + 1) * w * 4:4]
        for x, a in enumerate(row):
            if a > threshold:
                if x < l: l = x
                if x + 1 > r: r = x + 1
                if y < t: t = y
                b = y + 1
    if r <= l:
        raise SystemExit("empty frame")
    return l, t, r, b


def scale(w, h, px, nw, nh):
    """Area average, premultiplied, into nw x nh."""
    out = bytearray(nw * nh * 4)
    xs = [round(x * w / nw) for x in range(nw + 1)]
    ys = [round(y * h / nh) for y in range(nh + 1)]
    for oy in range(nh):
        y0, y1 = ys[oy], max(ys[oy + 1], ys[oy] + 1)
        for ox in range(nw):
            x0, x1 = xs[ox], max(xs[ox + 1], xs[ox] + 1)
            r = g = b = a = 0
            n = (y1 - y0) * (x1 - x0)
            for y in range(y0, y1):
                i = (y * w + x0) * 4
                for x in range(x0, x1):
                    pa = px[i + 3]
                    r += px[i] * pa
                    g += px[i + 1] * pa
                    b += px[i + 2] * pa
                    a += pa
                    i += 4
            o = (oy * nw + ox) * 4
            if a:
                out[o] = r // a
                out[o + 1] = g // a
                out[o + 2] = b // a
                aa = a // n
                out[o + 3] = 255 if aa >= 250 else (0 if aa <= 4 else aa)
    return out


def bleed(w, h, px, passes=4):
    """Copy the color of an opaque neighbour into each transparent pixel."""
    for _ in range(passes):
        todo = []
        for y in range(h):
            for x in range(w):
                i = (y * w + x) * 4
                if px[i + 3] or px[i] or px[i + 1] or px[i + 2]:
                    continue
                for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1)):
                    nx, ny = x + dx, y + dy
                    if 0 <= nx < w and 0 <= ny < h:
                        j = (ny * w + nx) * 4
                        if px[j + 3] or px[j] or px[j + 1] or px[j + 2]:
                            todo.append((i, px[j:j + 3]))
                            break
        if not todo:
            break
        for i, c in todo:
            px[i:i + 3] = c
    return px


def blit(dw, dh, dst, sw, sh, src, x0, y0):
    for y in range(sh):
        d = ((y0 + y) * dw + x0) * 4
        dst[d:d + sw * 4] = src[y * sw * 4:(y + 1) * sw * 4]


def composite(w, h, px, cw, frames):
    """Copy frame 0 over frames 1.., keeping their saturated pixels."""
    for f in range(1, frames):
        for y in range(h):
            for x in range(cw):
                i = (y * w + f * cw + x) * 4
                r, g, b, a = px[i:i + 4]
                if a and max(r, g, b) - min(r, g, b) > 60:
                    continue
                j = (y * w + x) * 4
                px[i:i + 4] = px[j:j + 4]
    return px


def sheet(src, dst, frames, cw, ch, align, opaque, cropbox, comp=False, squash=1.0, tint=None):
    w, h, px = read(src)
    if tint:
        for i in range(w * h):
            for c in range(3):
                px[i * 4 + c] = int(px[i * 4 + c] * tint[c])
    if cropbox:
        l, t, r, b = cropbox
        w, h, px = crop(w, h, px, l, t, w - r, h - b)
    if opaque:
        out = scale(w, h, px, cw, ch)
        avg = [sum(out[x * 4 + c] for x in range(cw)) // cw for c in range(3)]
        for x in range(cw):
            out[x * 4:x * 4 + 3] = bytes(avg)
        write(dst, cw, ch, out)
        return
    fw = w // frames
    boxes = []
    for f in range(frames):
        l, t, r, b = bbox(fw, h, crop(w, h, px, f * fw, 0, (f + 1) * fw, h)[2])
        boxes.append((f * fw + l, t, f * fw + r, b))
    maxw = max(r - l for l, t, r, b in boxes)
    maxh = max(b - t for l, t, r, b in boxes)
    s = min(cw / maxw, ch / (maxh * squash))
    out = bytearray(cw * frames * ch * 4)
    for f, (l, t, r, b) in enumerate(boxes):
        fw2, fh2 = max(1, round((r - l) * s)), max(1, round((b - t) * s * squash))
        img = scale(*crop(w, h, px, l, t, r, b), fw2, fh2)
        x = f * cw + (cw - fw2) // 2
        y = ch - fh2 if align == "bottom" else (ch - fh2) // 2
        blit(cw * frames, ch, out, fw2, fh2, img, x, y)
    if comp:
        composite(cw * frames, ch, out, cw, frames)
    write(dst, cw * frames, ch, bleed(cw * frames, ch, out))


def pack(dst, srcs, vertical=False):
    imgs = [read(s) for s in srcs]
    if vertical:
        w = max(i[0] for i in imgs)
        h = sum(i[1] for i in imgs)
    else:
        h = max(i[1] for i in imgs)
        w = sum(i[0] for i in imgs)
    out = bytearray(w * h * 4)
    x = y = 0
    for iw, ih, ipx in imgs:
        blit(w, h, out, iw, ih, ipx, x, y)
        if vertical:
            y += ih
        else:
            x += iw
    write(dst, w, h, out)


def main():
    args = sys.argv[1:]
    frames, cell, align, opaque, cropbox, comp, squash, tint = 1, (128, 128), "bottom", False, None, False, 1.0, None
    if args and args[0] in ("--pack", "--stack"):
        pack(args[1], args[2:], args[0] == "--stack")
        return
    files = []
    while args:
        a = args.pop(0)
        if a == "--frames":
            frames = int(args.pop(0))
        elif a == "--cell":
            cell = tuple(int(v) for v in args.pop(0).split("x"))
        elif a == "--align":
            align = args.pop(0)
        elif a == "--opaque":
            opaque = True
        elif a == "--crop":
            cropbox = tuple(int(v) for v in args.pop(0).split(","))
        elif a == "--composite":
            comp = True
        elif a == "--squash":
            squash = float(args.pop(0))
        elif a == "--tint":
            tint = tuple(float(v) for v in args.pop(0).split(","))
        else:
            files.append(a)
    if len(files) != 2:
        raise SystemExit(__doc__)
    sheet(files[0], files[1], frames, cell[0], cell[1], align, opaque, cropbox, comp, squash, tint)


if __name__ == "__main__":
    main()
