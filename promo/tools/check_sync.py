#!/usr/bin/env python3
"""Checks that the logged clicks line up with what the recorded clips show.

For each flow, finds the moments the picture changes (frame-to-frame difference) and matches each
logged click to the nearest change within 0.5 s. Reports the offset (screen change minus click time).
A small, steady offset is recording latency; a large or uneven one means the cursor overlay will drift.

With --apply, the median offset is written back into cursor-path.json: every event time moves by that
amount, and sync_correction_seconds records it. Run it once per recording, after record.mjs.

Usage: check_sync.py <promo_dir> [--apply]      (needs ffmpeg and numpy)
"""
import json
import os
import subprocess
import sys

import numpy as np

W, H = 195, 422  # half-resolution grey frames are enough to see a screen change
THRESHOLD = 0.25  # mean grey-level change per pixel that counts as a screen change
WINDOW = 0.5  # seconds: how far a click may be from its screen change


def gray_frames(path):
    raw = subprocess.run(
        ["ffmpeg", "-loglevel", "error", "-i", path, "-vf", f"scale={W}:{H}", "-f", "rawvideo", "-pix_fmt", "gray", "-"],
        check=True, capture_output=True,
    ).stdout
    n = len(raw) // (W * H)
    return np.frombuffer(raw, np.uint8).reshape(n, H, W).astype(float)


def main():
    args = [a for a in sys.argv[1:] if not a.startswith("--")]
    apply = "--apply" in sys.argv[1:]
    promo = os.path.abspath(args[0] if args else os.path.join(os.path.dirname(__file__), ".."))
    with open(os.path.join(promo, "cursor-path.json"), encoding="utf-8") as f:
        path = json.load(f)
    if not path.get("recorded"):
        print("cursor-path.json has no recording. Nothing to check.")
        sys.exit(2)

    worst = 0.0
    all_offsets = []
    for flow in path["flows"]:
        clip = os.path.join(promo, "raw", flow["clip"])
        frames = gray_frames(clip)
        diffs = np.abs(np.diff(frames, axis=0)).mean(axis=(1, 2))
        changes = [(i + 1) / 30.0 for i, v in enumerate(diffs) if v > THRESHOLD]
        clicks = [e["t"] for e in flow["events"] if e["type"] == "click"]
        offsets = []
        for c in clicks:
            near = [ch - c for ch in changes if abs(ch - c) <= WINDOW]
            if near:
                offsets.append(min(near, key=abs))
        all_offsets += offsets
        line = f"{flow['id']}: {len(clicks)} clicks, {len(offsets)} matched to a screen change"
        if offsets:
            line += f", offsets (s): {', '.join(f'{o:+.3f}' for o in offsets)}"
            worst = max(worst, max(abs(o) for o in offsets))
        print(line)

    if not all_offsets:
        print("FAIL: no click matched a screen change")
        sys.exit(1)
    med = float(np.median(all_offsets))
    spread = float(np.max(all_offsets) - np.min(all_offsets))
    print(f"median offset {med:+.3f}s, spread {spread:.3f}s, worst |offset| {worst:.3f}s")
    if worst > 0.2 or spread > 0.15:
        print("FAIL: cursor and screen are out of step (limit: |offset| 0.20 s, spread 0.15 s)")
        sys.exit(1)
    if apply:
        if "sync_correction_seconds" in path:
            print("FAIL: a sync correction was already applied to this recording. Record again before applying.")
            sys.exit(1)
        shift = round(med, 3)
        for flow in path["flows"]:
            for e in flow["events"]:
                e["t"] = round(max(0.0, e["t"] + shift), 3)
        path["sync_correction_seconds"] = shift
        with open(os.path.join(promo, "cursor-path.json"), "w", encoding="utf-8") as f:
            json.dump(path, f, indent=2)
        print(f"applied sync correction {shift:+.3f}s to all cursor events (cursor-path.json)")
    print("PASS: clicks line up with the screen")


if __name__ == "__main__":
    main()
