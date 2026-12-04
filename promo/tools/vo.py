#!/usr/bin/env python3
"""Neural voiceover: one edge-tts file per beat, measured with ffprobe.

Voice and rate come from script/beats.json (en-US-AndrewMultilingualNeural, -5%, as the brief asks).
The spoken text is the beat's 'vo' line with its line breaks turned into spaces, so the voice reads
the same words as the captions. Each file is listed in audio/vo/manifest.json with its text, voice,
rate and measured length. tools/build_timeline.py reads that manifest and refuses a file whose text,
voice or rate no longer matches the script, so run this again after changing a line.

A line is reused when its text, voice and rate are unchanged (--fresh re-synthesizes every line).
If the service keeps failing after retries, this exits with an error. The brief's fallback then applies:
set voice_mode to "captions-only" in script/beats.json, rebuild the timeline, and say so in the report.

Usage: vo.py <promo_dir> [--fresh]
"""
import asyncio
import json
import os
import re
import subprocess
import sys

import edge_tts

PROMO = os.path.abspath(sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(__file__), ".."))
SCRIPT = os.path.join(PROMO, "script", "beats.json")
VO_DIR = os.path.join(PROMO, "audio", "vo")
MANIFEST = os.path.join(VO_DIR, "manifest.json")
FRESH = "--fresh" in sys.argv[2:]
ATTEMPTS = 4
MIN_PEAK_DB = -30.0  # quieter than this means the file is effectively silent


def probe_duration(path):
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
    return float(m.group(1)) if m else -999.0


async def synth(text, voice, rate, path):
    # The edge-tts service sometimes drops a connection before audio starts. Retry with backoff.
    for i in range(1, ATTEMPTS + 1):
        try:
            await edge_tts.Communicate(text, voice, rate=rate).save(path)
            if os.path.exists(path) and os.path.getsize(path) > 0:
                return
        except Exception as exc:  # noqa: BLE001 - report and retry
            print(f"  attempt {i} failed: {exc.__class__.__name__}", file=sys.stderr)
        await asyncio.sleep(2 * i)
    raise RuntimeError(f"edge-tts failed after {ATTEMPTS} attempts for: {text[:50]!r}")


def main():
    with open(SCRIPT, encoding="utf-8") as f:
        spec = json.load(f)
    if spec.get("voice_mode") != "neural":
        raise SystemExit('script/beats.json voice_mode is not "neural"; nothing to do.')
    os.makedirs(VO_DIR, exist_ok=True)

    voice, rate = spec["voice"], spec["rate"]
    manifest = {}
    if os.path.exists(MANIFEST) and not FRESH:
        with open(MANIFEST, encoding="utf-8") as f:
            manifest = json.load(f)

    for beat in spec["beats"]:
        if not beat.get("vo"):
            continue
        text = " ".join(beat["vo"].split("\n"))
        mp3 = os.path.join(VO_DIR, f"{beat['id']}.mp3")
        old = manifest.get(beat["id"])
        reuse = (not FRESH and old is not None and os.path.exists(mp3)
                 and old["text"] == text and old["voice"] == voice and old["rate"] == rate)
        if reuse:
            print(f"{beat['id']:<18} reused  {old['seconds']:6.3f} s")
            continue
        asyncio.run(synth(text, voice, rate, mp3))
        peak = peak_db(mp3)
        if peak < MIN_PEAK_DB:
            raise SystemExit(f"{beat['id']}: the file is almost silent ({peak:.1f} dB peak). Not used.")
        seconds = round(probe_duration(mp3), 3)
        manifest[beat["id"]] = {
            "file": os.path.relpath(mp3, PROMO),
            "text": text,
            "voice": voice,
            "rate": rate,
            "seconds": seconds,
            "peak_db": round(peak, 1),
        }
        print(f"{beat['id']:<18} synth   {seconds:6.3f} s  peak {peak:6.1f} dB")

    with open(MANIFEST, "w", encoding="utf-8") as f:
        json.dump(manifest, f, ensure_ascii=False, indent=2)
        f.write("\n")
    print(f"manifest: {MANIFEST} ({len(manifest)} lines)")


if __name__ == "__main__":
    main()
