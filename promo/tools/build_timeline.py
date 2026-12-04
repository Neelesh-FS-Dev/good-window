#!/usr/bin/env python3
"""Builds promo/timeline.json from script/beats.json.

Two modes, set by "voice_mode" in script/beats.json:
  - "neural": each beat with a line is at least lead + spoken line + tail long. The spoken length is
    measured by tools/vo.py (audio/vo/manifest.json). The beat is the longer of that and its 'duration'
    (the on-screen minimum). The caption runs while the line is spoken.
  - "captions-only": each beat lasts its 'duration'. The caption runs for the whole beat.

Every length is set on the 30 fps frame grid. The total must be within 3 s of the target (brief: 40 s,
range 30 to 50). If it is not, change the script and run this again.

Remotion reads start, duration, vo, vo_seconds, vo_offset, card and on_screen*, so those names stay.

Usage: build_timeline.py <promo_dir>
"""
import json
import math
import os
import sys

PROMO = os.path.abspath(sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(__file__), ".."))
FPS = 30
TARGET = 40.0
TOLERANCE = 3.0
LEAD = 0.15  # silence before a spoken line, seconds
TAIL = 0.30  # silence after a spoken line, seconds


def main():
    with open(os.path.join(PROMO, "script", "beats.json"), encoding="utf-8") as f:
        script = json.load(f)
    mode = script.get("voice_mode", "captions-only")
    if mode not in ("neural", "captions-only"):
        raise SystemExit(f"unknown voice_mode {mode!r}")

    manifest = {}
    if mode == "neural":
        path = os.path.join(PROMO, "audio", "vo", "manifest.json")
        if not os.path.exists(path):
            raise SystemExit("audio/vo/manifest.json is missing. Run tools/vo.py first.")
        with open(path, encoding="utf-8") as f:
            manifest = json.load(f)

    problems = []
    beats = []
    frames_so_far = 0
    for b in script["beats"]:
        min_frames = b["duration"] * FPS
        if abs(min_frames - round(min_frames)) > 1e-6:
            problems.append(f"{b['id']}: duration {b['duration']} s is not on the 30 fps frame grid")
        min_frames = round(min_frames)
        vo = b.get("vo")
        vo_file = None
        vo_offset = 0.0
        vo_seconds = 0.0
        frames = min_frames

        if vo and mode == "neural":
            text = " ".join(vo.split("\n"))
            m = manifest.get(b["id"])
            if not m or m["text"] != text or m["voice"] != script["voice"] or m["rate"] != script["rate"]:
                problems.append(f"{b['id']}: audio/vo is out of date for this line. Run tools/vo.py again.")
                m = {"seconds": 0.0, "file": None}
            vo_file = m["file"]
            vo_seconds = round(m["seconds"], 3)
            vo_offset = LEAD
            frames = max(min_frames, math.ceil((LEAD + vo_seconds + TAIL) * FPS - 1e-9))
        elif vo:
            vo_seconds = frames / FPS  # captions-only: the caption runs for the whole beat

        length = frames / FPS
        out = {
            "id": b["id"],
            "name": b["name"],
            "start": round(frames_so_far / FPS, 6),
            "duration": round(length, 6),
            "vo": vo,
            "vo_seconds": round(vo_seconds, 6),
            "vo_offset": vo_offset,
            "vo_file": vo_file,
        }
        for key in ("on_screen", "on_screen_large", "on_screen_caption", "card"):
            if b.get(key):
                out[key] = b[key]
        beats.append(out)
        frames_so_far += frames

    total = frames_so_far / FPS
    if abs(total - TARGET) > TOLERANCE:
        problems.append(f"total {total:.3f} s is outside the target {TARGET} s by more than {TOLERANCE} s")
    if problems:
        print("PROBLEMS (timeline not written):")
        for p in problems:
            print("  - " + p)
        sys.exit(1)

    timeline = {
        "voice_mode": mode,
        "language": script.get("language", "en"),
        "voice": script.get("voice") if mode == "neural" else None,
        "rate": script.get("rate") if mode == "neural" else None,
        "lead_pad": LEAD if mode == "neural" else 0.0,
        "tail_pad": TAIL if mode == "neural" else 0.0,
        "fps": FPS,
        "target_seconds": TARGET,
        "total_seconds": round(total, 6),
        "beats": beats,
    }
    with open(os.path.join(PROMO, "timeline.json"), "w", encoding="utf-8") as f:
        json.dump(timeline, f, indent=2, ensure_ascii=False)
        f.write("\n")

    print(f"wrote timeline.json ({mode}): {len(beats)} beats, total {total:.3f} s "
          f"(target {TARGET:.0f} s, limit +/-{TOLERANCE:.0f} s)")
    for b in beats:
        voice = f"voice {b['vo_seconds']:.2f} s" if b["vo_file"] else ("caption only" if b["vo"] else "silent")
        print(f"  {b['id']:<18} {b['start']:7.3f} -> {b['start'] + b['duration']:7.3f}  ({b['duration']:.3f} s, {voice})")


if __name__ == "__main__":
    main()
