#!/usr/bin/env python3
"""Builds captions.srt and captions.vtt from the beat timings in timeline.json.

Each caption is the narration line of a beat (the 'vo' field), shown for the whole beat. A line break
in the script ("\\n") sets the two lines. Limits from the brief:
  - under 42 characters per line (so at most 41), at most two lines per caption
  - reading speed under 17 characters per second, counting spaces
Captions must be complete and readable with the sound off (captions-only version).

Usage: captions.py <promo_dir>
"""
import json
import os
import sys

PROMO = os.path.abspath(sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(__file__), ".."))
MAX_LINE = 41
MAX_CPS = 17.0


def fmt_time(seconds, sep):
    ms = int(round(seconds * 1000))
    h, ms = divmod(ms, 3600_000)
    m, ms = divmod(ms, 60_000)
    s, ms = divmod(ms, 1000)
    return f"{h:02d}:{m:02d}:{s:02d}{sep}{ms:03d}"


def main():
    with open(os.path.join(PROMO, "timeline.json"), encoding="utf-8") as f:
        timeline = json.load(f)

    cues = []
    problems = []
    for b in timeline["beats"]:
        if not b.get("vo"):
            continue
        start = b["start"] + b.get("vo_offset", 0.0)
        end = start + b["vo_seconds"]
        lines = b["vo"].split("\n")
        text = " ".join(lines)
        cps = len(text) / b["vo_seconds"]
        if len(lines) > 2:
            problems.append(f"{b['id']}: {len(lines)} lines (limit 2)")
        for line in lines:
            if len(line) > MAX_LINE:
                problems.append(f"{b['id']}: line of {len(line)} characters (limit {MAX_LINE}): {line}")
        if cps > MAX_CPS:
            problems.append(f"{b['id']}: {cps:.1f} characters per second (limit {MAX_CPS})")
        if cues and start < cues[-1]["end"] - 1e-6:
            problems.append(f"{b['id']}: starts before the previous caption ends")
        cues.append({"id": b["id"], "start": start, "end": end, "lines": lines, "cps": cps, "chars": len(text)})

    srt, vtt = [], ["WEBVTT", ""]
    for i, c in enumerate(cues, 1):
        body = "\n".join(c["lines"])
        srt.append(f"{i}\n{fmt_time(c['start'], ',')} --> {fmt_time(c['end'], ',')}\n{body}\n")
        vtt.append(f"{c['id']}\n{fmt_time(c['start'], '.')} --> {fmt_time(c['end'], '.')}\n{body}\n")

    with open(os.path.join(PROMO, "captions.srt"), "w", encoding="utf-8") as f:
        f.write("\n".join(srt))
    with open(os.path.join(PROMO, "captions.vtt"), "w", encoding="utf-8") as f:
        f.write("\n".join(vtt))

    print(f"{len(cues)} captions written (captions.srt, captions.vtt)")
    for c in cues:
        print(f"  {c['id']:<18} {c['start']:7.3f}-{c['end']:7.3f}  {c['cps']:5.1f} cps  {' | '.join(c['lines'])}")
    if problems:
        print("PROBLEMS:")
        for p in problems:
            print("  - " + p)
        sys.exit(1)
    print("All caption limits pass.")


if __name__ == "__main__":
    main()
