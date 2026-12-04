#!/usr/bin/env bash
# Copies the promo inputs into the Remotion project. Run before every render.
# FINAL=1 makes the run fail while any deliverable input is missing (a public link, recordings, music).
set -euo pipefail

PROMO="$(cd "$(dirname "$0")/.." && pwd)"
REPO="$(cd "$PROMO/.." && pwd)"
REMO="$PROMO/remotion"
FINAL="${FINAL:-0}"

fail() { echo "sync_assets: $*" >&2; exit 1; }

mkdir -p "$REMO/src/data" "$REMO/public/fonts" "$REMO/public/audio" "$REMO/public/brand" "$REMO/public/raw"

[ -f "$PROMO/timeline.json" ] || fail "timeline.json missing. Run tools/build_timeline.py first."
[ -f "$PROMO/config.json" ] || fail "config.json missing."
[ -f "$PROMO/cursor-path.json" ] || fail "cursor-path.json missing. The recorder writes it."
[ -f "$PROMO/audio/mix.wav" ] || fail "audio/mix.wav missing. Run tools/mix.py first."

cp "$PROMO/timeline.json" "$REMO/src/data/timeline.json"
cp "$PROMO/config.json" "$REMO/src/data/config.json"
cp "$PROMO/cursor-path.json" "$REMO/src/data/cursor-path.json"
cp "$PROMO/audio/mix.wav" "$REMO/public/audio/mix.wav"

# Brand icon, read from the app's own asset (not modified).
cp "$REPO/mobile/assets/icon.png" "$REMO/public/brand/icon.png"

# Inter (OFL), Latin subsets, from the installed @fontsource package.
for w in 400 600 700 800; do
  cp "$REMO/node_modules/@fontsource/inter/files/inter-latin-$w-normal.woff2" "$REMO/public/fonts/"
done

# Recordings present in promo/raw, and which flow each one belongs to.
rm -f "$REMO/public/raw/"*.mp4 2>/dev/null || true
python3 - "$PROMO" "$REMO" <<'PY'
import glob, json, os, sys
promo, remo = sys.argv[1], sys.argv[2]
clips = {}
for path in sorted(glob.glob(os.path.join(promo, "raw", "*.mp4"))):
    name = os.path.basename(path)
    flow_id = os.path.splitext(name)[0]
    clips[flow_id] = name
    os.system(f'cp "{path}" "{os.path.join(remo, "public", "raw", name)}"')
with open(os.path.join(remo, "src", "data", "footage.json"), "w", encoding="utf-8") as f:
    json.dump(clips, f, indent=2)
print("footage:", clips or "none (DRAFT: slates shown)")
PY

if [ "$FINAL" = "1" ]; then
  python3 - "$PROMO" <<'PY' || exit 1
import json, os, sys
promo = sys.argv[1]
cfg = json.load(open(os.path.join(promo, "config.json"), encoding="utf-8"))
missing = []
if not (cfg.get("app_link") or cfg.get("repo_url")):
    missing.append("a public link in promo/config.json: app_link, or repo_url while no app URL exists")
flows = ["flow-1-add-place", "flow-2-forecast-activities", "flow-3-alert"]
for f in flows:
    if not os.path.exists(os.path.join(promo, "raw", f + ".mp4")):
        missing.append(f"promo/raw/{f}.mp4 (live recording)")
if not os.path.exists(os.path.join(promo, "audio", "music.json")):
    missing.append("licensed music track: audio/music.wav and audio/music.json (none supplied yet)")
if not json.load(open(os.path.join(promo, "cursor-path.json"), encoding="utf-8")).get("recorded"):
    missing.append("promo/cursor-path.json with recorded: true")
if missing:
    print("FINAL render blocked. Missing:", file=sys.stderr)
    for m in missing:
        print("  - " + m, file=sys.stderr)
    sys.exit(1)
print("FINAL inputs complete.")
PY
fi

echo "sync_assets: done"
