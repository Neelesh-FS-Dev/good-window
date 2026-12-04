#!/usr/bin/env python3
"""Checks that key content sits inside the central 1080 x 1080 square of a render.

The area outside the square (the bands) may hold only the scene background. For each sampled frame,
the bands must be a single colour within a small tolerance. Any text, icon or card that leaks out
of the square shows up as extra colour variation in a band.

Whip-in transitions move the whole scene sideways on purpose (0.35 s), so frames inside each
whip window are skipped. Those windows are the first 0.4 s of every whip-in beat in timeline.json.

Usage: check_crop.py <video.mp4> <width> <height> <timeline.json> [step_seconds]
Needs ffmpeg and numpy.
"""
import json
import subprocess
import sys

import numpy as np

WHIP_BEATS = {"b2-hook", "b3a-add-place", "b3b-forecast", "b3c-alert", "b4a-card-score", "b5-built-with"}
WHIP_SECONDS = 0.4


def frames(video, w, h, step, fps=30):
    # Exact frames every `step` seconds (select on frame number, so the time labels are exact).
    every = round(step * fps)
    cmd = ["ffmpeg", "-loglevel", "error", "-i", video, "-vf", "select=not(mod(n\\,%d))" % every,
           "-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "rgb24", "-"]
    raw = subprocess.run(cmd, check=True, capture_output=True).stdout
    size = w * h * 3
    for i in range(len(raw) // size):
        yield i * every / fps, np.frombuffer(raw[i * size:(i + 1) * size], dtype=np.uint8).reshape(h, w, 3)


def in_whip(t, timeline):
    for b in timeline["beats"]:
        if b["id"] in WHIP_BEATS and b["start"] <= t < b["start"] + WHIP_SECONDS:
            return True
    return False


def band_spread(arr, mask):
    """Largest per-channel range of pixels inside the mask, and the mean colour."""
    px = arr[mask]
    if px.size == 0:
        return 0, None
    spread = int((px.max(axis=0).astype(int) - px.min(axis=0).astype(int)).max())
    return spread, px.mean(axis=0).round().astype(int).tolist()


def main():
    video, w, h = sys.argv[1], int(sys.argv[2]), int(sys.argv[3])
    with open(sys.argv[4], encoding="utf-8") as f:
        timeline = json.load(f)
    step = float(sys.argv[5]) if len(sys.argv) > 5 else 0.5
    size = 1080
    mask = np.ones((h, w), dtype=bool)
    if w >= h:  # 16:9: bands are left and right
        x0 = (w - size) // 2
        mask[:, x0:x0 + size] = False
    else:  # 4:5: bands are top and bottom
        y0 = (h - size) // 2
        mask[y0:y0 + size, :] = False

    worst = (0, None, None)
    checked = 0
    skipped = 0
    for t, arr in frames(video, w, h, step):
        if in_whip(t, timeline):
            skipped += 1
            continue
        spread, colour = band_spread(arr, mask)
        checked += 1
        if spread > worst[0]:
            worst = (spread, t, colour)
    print(f"{video}: {checked} steady frames sampled every {step}s ({skipped} whip frames skipped); "
          f"widest colour range in the bands = {worst[0]} (at t={worst[1]}s)")
    tol = 6  # video compression noise
    if worst[0] > tol:
        print(f"FAIL: content outside the central 1080x1080 square (range {worst[0]} > {tol})")
        sys.exit(1)
    print("PASS: bands outside the central 1080x1080 square are plain background")


if __name__ == "__main__":
    main()
