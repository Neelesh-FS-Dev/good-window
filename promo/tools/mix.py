#!/usr/bin/env python3
"""Mixes the sound effects and, once supplied, the licensed music track into promo/audio/mix.wav.

Captions-only version: there is no voiceover. The voice path runs only if a beat has a vo_file
(neural mode, not used in this version).

Cues are placed on exact frames at 30 fps, from promo/timeline.json and promo/cursor-path.json:
  - rising tone .......... frame 0 (logo reveal)
  - whoosh ............... first frame of each whip-in beat
  - click ................ the frame of each recorded click (cursor-path.json)
  - chime ................ first frame of the end card
Levels: voice at -16 LUFS (its own pass), effects at their own gains (sfx peaks near -6 dBFS before the mix).
Music, if promo/audio/music.wav exists: normalised to -22 LUFS in its own pass, looped to length,
1 s fade in and 2 s fade out, and ducked by 10 dB (to about -32 LUFS) while a voice line plays.
It needs promo/audio/music.json (track, author, source URL, licence).
A limiter keeps true peaks under -1 dBFS.

Usage: mix.py <promo_dir>
"""
import json
import math
import os
import subprocess
import sys

PROMO = os.path.abspath(sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(__file__), ".."))
FPS = 30
SR = 48000
MUSIC_LUFS = -22.0

# Whip-in cuts that get a whoosh (scene starts). The end card is a fade, so it gets no whoosh.
WHOOSH_BEATS = ["b2-hook", "b3a-add-place", "b3b-forecast", "b3c-alert", "b4a-card-score", "b5-built-with"]
# Flow beats match promo/remotion/src/flows.ts.
FLOW_BEATS = {"flow-1-add-place": "b3a-add-place", "flow-2-forecast-activities": "b3b-forecast", "flow-3-alert": "b3c-alert"}

SFX_GAIN = {"rise": 0.8, "whoosh": 0.8, "click": 0.7, "chime": 0.8}  # sfx peaks sit near -6 dBFS before this
DUCK_DB = -10.0  # music drops from -22 LUFS to about -32 LUFS while a voice line plays
DUCK_RAMP = 0.25  # seconds to fade the music down and back up around each line


def duck_filter(intervals):
    """Music gain envelope: DUCK_DB under each voice interval, with short ramps. None if no voice."""
    if not intervals:
        return None
    terms = [
        f"clip((t-{a - DUCK_RAMP:.3f})/{DUCK_RAMP},0,1)*clip(({b + DUCK_RAMP:.3f}-t)/{DUCK_RAMP},0,1)"
        for a, b in intervals
    ]
    depth = 1 - 10 ** (DUCK_DB / 20)
    return f"volume=eval=frame:volume='1-{depth:.4f}*({'+'.join(terms)})'"


def load(path):
    with open(os.path.join(PROMO, path), encoding="utf-8") as f:
        return json.load(f)


def frame_time(seconds):
    """Snap a time to the frame grid and return the exact frame time."""
    return round(seconds * FPS) / FPS


def normalize_file(src, dst, loudnorm):
    """Loudness-normalise one file in its own pass (loudnorm inside the mix graph drops tails of short clips).

    The result is checked against the source length.
    """
    os.makedirs(os.path.dirname(dst), exist_ok=True)
    subprocess.run(
        ["ffmpeg", "-y", "-loglevel", "error", "-i", src,
         "-af", f"aformat=sample_rates={SR}:channel_layouts=stereo,{loudnorm}",
         "-ar", str(SR), "-ac", "2", dst],
        check=True,
    )
    a, b = probe_duration(src), probe_duration(dst)
    if abs(a - b) > 0.02:
        raise SystemExit(f"loudnorm changed the length of {os.path.basename(src)}: {a:.3f}s -> {b:.3f}s")
    return dst


def probe_duration(path):
    out = subprocess.run(
        ["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "default=nw=1:nk=1", path],
        check=True, capture_output=True, text=True,
    ).stdout.strip()
    return float(out)


def main():
    timeline = load("timeline.json")
    beats = {b["id"]: b for b in timeline["beats"]}
    total = timeline["total_seconds"]

    inputs = []
    parts = []
    labels = []  # every input that goes into the sum, in order
    idx = 0

    def add(path, start, gain_or_chain):
        nonlocal idx
        inputs.extend(["-i", path])
        ms = start * 1000
        parts.append(
            f"[{idx}:a]aformat=sample_rates={SR}:channel_layouts=stereo,"
            f"adelay={ms:.3f}|{ms:.3f},{gain_or_chain}[a{idx}]"
        )
        labels.append(f"[a{idx}]")
        idx += 1

    # Voice: only for beats that have a voice file (neural mode).
    voice_count = 0
    voice_intervals = []
    for b in timeline["beats"]:
        if b.get("vo_file"):
            src = os.path.join(PROMO, b["vo_file"])
            norm = normalize_file(src, os.path.join(PROMO, "audio", "vo_norm", os.path.basename(src).replace(".mp3", ".wav")),
                                  "loudnorm=I=-16:TP=-3:LRA=7")
            v_start = frame_time(b["start"] + b.get("vo_offset", 0.0))
            add(norm, v_start, "volume=1.0")
            voice_intervals.append((v_start, v_start + b["vo_seconds"]))
            voice_count += 1

    # Sound effects on exact frames.
    sfx = [("rise", frame_time(beats["b1-logo"]["start"]))]
    sfx += [("whoosh", frame_time(beats[bid]["start"])) for bid in WHOOSH_BEATS]
    sfx.append(("chime", frame_time(beats["b6-cta"]["start"])))

    cursor = load("cursor-path.json")
    clicks = 0
    if cursor.get("recorded"):
        for flow in cursor.get("flows", []):
            beat_id = FLOW_BEATS.get(flow["id"])
            if not beat_id:
                continue
            for ev in flow.get("events", []):
                if ev.get("type") == "click":
                    sfx.append(("click", frame_time(beats[beat_id]["start"] + ev["t"])))
                    clicks += 1

    for name, start in sfx:
        add(os.path.join(PROMO, "sfx", f"{name}.wav"), start, f"volume={SFX_GAIN[name]}")

    # Music: one licensed track, normalised, looped and faded.
    music_src = os.path.join(PROMO, "audio", "music.wav")
    has_music = os.path.exists(music_src)
    if has_music:
        if not os.path.exists(os.path.join(PROMO, "audio", "music.json")):
            raise SystemExit("audio/music.wav needs audio/music.json (track, author, source URL, licence) first")
        norm = normalize_file(music_src, os.path.join(PROMO, "audio", "music_norm.wav"),
                              f"loudnorm=I={MUSIC_LUFS}:TP=-3:LRA=11")
        inputs.extend(["-i", norm])
        # A finite loop count: an endless loop keeps amix running and the mix never ends.
        music_len = probe_duration(norm)
        repeats = math.ceil(total / music_len)
        chain = (
            f"[{idx}:a]aformat=sample_rates={SR}:channel_layouts=stereo,"
            f"aloop=loop={repeats}:size={int(music_len * SR) + SR},atrim=0:{total:.3f},"
            f"afade=t=in:st=0:d=1,afade=t=out:st={total - 2:.3f}:d=2"
        )
        duck = duck_filter(voice_intervals)
        if duck:
            chain += "," + duck
        parts.append(chain + "[m]")
        labels.append("[m]")
        idx += 1

    parts.append(
        f"{''.join(labels)}amix=inputs={len(labels)}:normalize=0:duration=longest:dropout_transition=0,"
        f"apad,atrim=end={total:.3f},alimiter=limit=0.89:level=disabled,"
        f"aformat=sample_rates={SR}:channel_layouts=stereo[out]"
    )

    out = os.path.join(PROMO, "audio", "mix.wav")
    os.makedirs(os.path.dirname(out), exist_ok=True)
    cmd = ["ffmpeg", "-y", "-loglevel", "error", *inputs, "-filter_complex", ";".join(parts),
           "-map", "[out]", "-t", f"{total:.3f}", "-c:a", "pcm_s16le", "-ar", str(SR), out]
    subprocess.run(cmd, check=True)
    print(f"wrote {out}: {voice_count} voice lines, {len(sfx)} sound cues ({clicks} clicks), "
          f"music {'yes' if has_music else 'NOT SUPPLIED'}, {total:.3f}s")


if __name__ == "__main__":
    main()
