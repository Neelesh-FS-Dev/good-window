#!/usr/bin/env python3
"""Contact sheet of frames at the review times from the brief, each labelled with its time.

Usage: contact_sheet.py <video.mp4> <out.png> [frame_width]
Needs ffmpeg and Pillow.
"""
import os
import subprocess
import sys
import tempfile

from PIL import Image, ImageDraw, ImageFont

TIMES = [0, 2, 4, 7, 10, 14, 18, 22, 26, 30, 33, 37, 40]
COLS = 5


def grab(video, t, path, width):
    subprocess.run(
        ["ffmpeg", "-loglevel", "error", "-y", "-ss", str(t), "-i", video, "-frames:v", "1",
         "-vf", f"scale={width}:-2", path],
        check=True,
    )


def probe_duration(video):
    out = subprocess.run(
        ["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "default=nw=1:nk=1", video],
        check=True, capture_output=True, text=True,
    ).stdout.strip()
    return float(out)


def main():
    video, out = sys.argv[1], sys.argv[2]
    width = int(sys.argv[3]) if len(sys.argv) > 3 else 360
    font = None
    for cand in ["/System/Library/Fonts/Supplemental/Arial.ttf", "/System/Library/Fonts/Helvetica.ttc"]:
        if os.path.exists(cand):
            font = ImageFont.truetype(cand, 26)
            break
    font = font or ImageFont.load_default()

    last = probe_duration(video) - 1 / 30  # the last frame, for a review time that is at the very end
    tiles = []
    with tempfile.TemporaryDirectory() as tmp:
        for i, t in enumerate(TIMES):
            ts = min(t, last)
            p = os.path.join(tmp, f"f{i:02d}.png")
            grab(video, ts, p, width)
            im = Image.open(p).convert("RGB")
            d = ImageDraw.Draw(im)
            d.rectangle([0, 0, im.width, 36], fill=(0, 0, 0))
            label = f"t = {t} s" if ts == t else f"t = {t} s (last frame)"
            d.text((10, 4), label, fill=(255, 255, 255), font=font)
            tiles.append(im)

    w, h = tiles[0].size
    rows = (len(tiles) + COLS - 1) // COLS
    pad = 8
    sheet = Image.new("RGB", (COLS * w + (COLS + 1) * pad, rows * h + (rows + 1) * pad), (221, 221, 221))
    for i, im in enumerate(tiles):
        r, c = divmod(i, COLS)
        sheet.paste(im, (pad + c * (w + pad), pad + r * (h + pad)))
    sheet.save(out)
    print(f"contact sheet: {out} ({len(tiles)} frames, {w}x{h} each)")


if __name__ == "__main__":
    main()
