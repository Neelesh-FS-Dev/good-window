#!/usr/bin/env python3
"""Turns the verified freesound.org CC0 previews in sfx/source/ into the four cue files in sfx/.

Each cue is trimmed, faded and peak-normalised to -6 dBFS. The level in the final mix is set in mix.py.
Sources, authors and licences: sfx/sources.json (written when the previews were downloaded) and
promo/credits.txt. Each licence was read on the sound's freesound.org page before download.

Usage: make_sfx.py <promo_dir>
"""
import json
import os
import re
import subprocess
import sys

PROMO = os.path.abspath(sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(__file__), ".."))
SR = 48000
PEAK_TARGET_DB = -6.0
MAX_GAIN_DB = 12.0  # refuse to lift a quiet segment further; that would bring up the noise floor

# trim: seconds kept from the start (None keeps the whole file). Fades are in seconds.
CUES = {
    "whoosh": {"trim": 0.55, "fade_in": 0.02, "fade_out": 0.20},
    "click": {"trim": None, "fade_in": 0.0, "fade_out": 0.0},
    "rise": {"trim": 2.9, "fade_in": 0.05, "fade_out": 0.40},  # the riser builds across its whole length
    "chime": {"trim": 2.0, "fade_in": 0.0, "fade_out": 0.40},
}


def duration_of(path):
    out = subprocess.run(
        ["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "default=nw=1:nk=1", path],
        check=True, capture_output=True, text=True,
    ).stdout.strip()
    return float(out)


def peak_db(path):
    proc = subprocess.run(
        ["ffmpeg", "-hide_banner", "-i", path, "-af", "volumedetect", "-f", "null", "-"],
        check=True, capture_output=True, text=True,
    )
    m = re.search(r"max_volume: (-?[0-9.]+) dB", proc.stderr)
    if not m:
        raise SystemExit(f"could not measure peak of {path}")
    return float(m.group(1))


def main():
    with open(os.path.join(PROMO, "sfx", "sources.json"), encoding="utf-8") as f:
        sources = json.load(f)

    for cue, p in CUES.items():
        src = os.path.join(PROMO, sources[cue]["file"])
        dst = os.path.join(PROMO, "sfx", f"{cue}.wav")
        tmp = os.path.join(PROMO, "sfx", f".{cue}.tmp.wav")
        kept = p["trim"] if p["trim"] else duration_of(src)

        filters = []
        if p["trim"]:
            filters.append(f"atrim=0:{p['trim']}")
        filters.append("asetpts=N/SR/TB")
        if p["fade_in"]:
            filters.append(f"afade=t=in:st=0:d={p['fade_in']}")
        if p["fade_out"]:
            filters.append(f"afade=t=out:st={max(0.0, kept - p['fade_out']):.3f}:d={p['fade_out']}")
        filters.append(f"aformat=sample_rates={SR}:channel_layouts=stereo")

        subprocess.run(
            ["ffmpeg", "-y", "-loglevel", "error", "-i", src, "-af", ",".join(filters), "-c:a", "pcm_f32le", tmp],
            check=True,
        )
        gain = PEAK_TARGET_DB - peak_db(tmp)
        if gain > MAX_GAIN_DB:
            raise SystemExit(f"{cue}: the kept part of the source is {gain:.1f} dB below target; pick another segment")
        subprocess.run(
            ["ffmpeg", "-y", "-loglevel", "error", "-i", tmp, "-af", f"volume={gain:.2f}dB",
             "-c:a", "pcm_s16le", "-ar", str(SR), dst],
            check=True,
        )
        os.remove(tmp)
        print(f"{cue:<8} {duration_of(dst):6.3f} s  gain {gain:+.2f} dB  from freesound {sources[cue]['freesound_id']}")


if __name__ == "__main__":
    main()
