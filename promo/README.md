# Good Window promo video

42.9-second promo in English (target 40 s, limit +/- 3 s), with a neural voiceover (en-US-AndrewMultilingualNeural, -5%) and captions. Formats: 1080 x 1350 (LinkedIn 4:5) and 1920 x 1080 (16:9). Key content sits in the central 1080 x 1080 square.

**Status: final renders done (2026-12-04).** Open items are in `outputs/storyboard.md`, section "Status and open items".

- The live-app footage (`raw/`) was recorded on 2026-12-04 from localhost, the local web build and API, which the user approved for this build. It is not a public deployment and not a device recording. See "Local app for recording" below.
- The end card and LinkedIn post link to the public GitHub repo (`repo_url`), because no public app URL exists. `app_link` stays `null`; the FINAL guard accepts `repo_url` in its place.
- The music is Crimson Anthem by Kaino (CC0 1.0): `audio/music.json` (its WAV is downloaded again from the `download_url` listed there). The build could not listen to it, so listen to the finals before publishing.

## Layout

| Path | What it is |
|---|---|
| `facts.json` | Every fact the video uses, with its source (file path or command output). Also lists the limits the video must not claim |
| `script/beats.json` | Beat script: voice and rate, spoken lines (also the captions), on-screen text, feature cards, minimum beat lengths |
| `tools/vo.py` | Neural voice: one edge-tts file per spoken line, measured with ffprobe, listed in `audio/vo/manifest.json` |
| `tools/build_timeline.py` | Builds `timeline.json` from the script and the voice manifest. Checks the 30 fps grid and the 40 s target (+/- 3 s) |
| `tools/make_sfx.py` | Turns the verified freesound.org CC0 previews in `sfx/source/` into `sfx/*.wav` (see `sfx/sources.json`) |
| `tools/mix.py` | Mixes voice (-16 LUFS), effects and, when supplied, music (-22 LUFS, ducked 10 dB under each line) into `audio/mix.wav`. Peaks kept under -1 dBFS |
| `tools/captions.py` | Builds `captions.srt` and `captions.vtt` from the spoken timings. Checks line length and reading speed |
| `tools/check_claims.py` | Checks every fact reference resolves and that no unsupported claim words appear |
| `tools/record.mjs` | Playwright recorder for the three live-app flows (390 x 844 viewport, 2x). Exits if `LIVE_WEB_URL` is missing |
| `tools/check_sync.py` | Checks that logged clicks line up with the recorded screen changes; `--apply` writes the correction |
| `tools/sync_assets.sh` | Copies inputs into the Remotion project. `FINAL=1` refuses to run while any deliverable input is missing |
| `tools/contact_sheet.py` | Contact sheet at the brief's review times (0 to 40 s) |
| `tools/check_crop.py` | Checks that nothing sits outside the central 1080 x 1080 square |
| `remotion/` | Remotion project: scenes, cursor overlay, fonts, both crops, thumbnail |
| `raw/` | Recorded clips: the three live-app flows, from the local web build |
| `audio/`, `sfx/` | Voice files and manifest, the music licence record, and the CC0 sound sources. The WAV files are rebuilt by the scripts |
| `tmp/` | Not kept. The draft renders and review images are recreated by step 5 and step 6 |
| `outputs/` | Deliverables |

## Build order

The voice step needs edge-tts 7.4.2 (`pip install edge-tts==7.4.2` in a Python 3 venv). Run the steps in this order from `promo/`.

```sh
# 1. Voice: one file per spoken line; reuses lines whose text, voice and rate are unchanged
/path/to/venv/bin/python3 tools/vo.py .          # add --fresh to re-synthesize every line
# 2. Timeline from the measured voice lines and the script's minimum lengths
python3 tools/build_timeline.py .
# 3. Effects and mix. audio/music.wav is downloaded again from audio/music.json (download_url);
#    sfx/source/*.mp3 are downloaded again from the URLs in sfx/sources.json
python3 tools/make_sfx.py .
python3 tools/mix.py .
# 4. Captions and claims
python3 tools/captions.py .
python3 tools/check_claims.py .
# 5. Draft inputs and draft renders (live slots show a labelled DRAFT slate)
mkdir -p tmp/draft tmp/review
bash tools/sync_assets.sh
cd remotion && npm run draft:4x5 && npm run draft:16x9 && cd ..
# 6. Review
/path/to/venv/bin/python3 tools/contact_sheet.py tmp/draft/draft-4x5.mp4 tmp/review/contact-4x5.png 360
python3 tools/check_crop.py tmp/draft/draft-4x5.mp4 1080 1350 timeline.json 0.5
# 7. Recording (needs LIVE_WEB_URL and the local app running, see below). Writes raw/*.mp4 and cursor-path.json
cd tools && npm install && npx playwright install chromium && LIVE_WEB_URL=<web app URL> node record.mjs .. && python3 check_sync.py .. --apply && cd ..
# 8. Final (refuses until a public link (app_link or repo_url), the three recordings and the music track exist)
FINAL=1 bash tools/sync_assets.sh && cd remotion && npm run final:4x5 && npm run final:16x9 && npm run thumbnail
```

If the voice service fails after its retries, `vo.py` exits with an error. The fallback is to set `voice_mode` to `"captions-only"` in `script/beats.json`, run steps 2 to 8 again, and report it.

Reduced motion: `npx remotion render ... --props='{"reducedMotion":true}'`. Whip-pans become fades, and the ripple and press scale are removed.

## Local app for recording

The footage came from this machine (localhost, approved for this build). To record again, outside the repo:

1. Start a container runtime. Here it was Colima; Docker Desktop also works. Check with `docker info`.
2. Write a compose override. 8090 was in use by another local project, so the API goes to 8091, and the web origin on 8092 is allowed by CORS:

   ```yaml
   services:
     api:
       ports: !override ["8091:8080", "9090:9090"]
       environment:
         CORS_ALLOWED_ORIGINS: "http://localhost:8092,http://127.0.0.1:8092"
   ```

3. From the repo root, start only the database, cache and API: `docker-compose -f docker-compose.yml -f <override.yml> up -d --build postgres redis api`. Check `curl http://localhost:8091/readyz`. The root `.env` (gitignored) still supplies `JWT_SIGNING_KEY`.
4. Build the web app into a scratch folder, pointing it at the local API: `cd mobile && EXPO_PUBLIC_API_URL=http://localhost:8091 npx expo export -p web --output-dir <scratch>/webdist`. Setting the variable on the command line leaves `mobile/.env.local` unchanged.
5. Serve it: `python3 -m http.server 8092 --bind 127.0.0.1 --directory <scratch>/webdist`.
6. Record: `cd tools && LIVE_WEB_URL=http://localhost:8092 node record.mjs .. && python3 check_sync.py .. --apply`.
7. Stop what you started: the static server, and `docker-compose ... down`. Leave out `-v`, so the database volume is kept.

## Notes

- Spoken lines are the caption text. The line breaks in `script/beats.json` set the caption lines, and the voice reads the same words with the breaks turned into spaces.
- A beat with a line lasts at least `lead + spoken line + tail` (0.15 s, 0.30 s), and at least its `duration`. Changing a line means running step 1 again; `build_timeline.py` rejects a stale manifest.
- The total must stay within 3 s of 40 s. If it does not, shorten a line or lower a minimum, then rebuild.
- The live-app beats are set to the recorded clip lengths: `duration` 8.5 s (flow 1, clip 8.40 s), 8.0 s (flow 2, clip 7.97 s), and flow 3 is held by its voice line (4.03 s, clip 3.50 s). If the recordings change, set them again, rerun steps 2 to 4, and run the sync check.
- The earlier Hinglish version (voiceover, captions, storyboard) is not used. Its archive was removed in the clean-up.

## Clean-up (2026-12-04)

Kept: the two final videos (`outputs/final-*.mp4`), the recorded footage (`raw/flow-*.mp4`), the thumbnail, all scripts, configuration, timing and licence records, and the text outputs.

Removed, and how to get each back:

- `remotion/node_modules/` and `tools/node_modules/`: run `npm ci` in `remotion/` and in `tools/`.
- `tmp/` (draft renders, review images, the Hinglish archive): recreated by step 5 and step 6.
- `audio/mix.wav`, `audio/music.wav`, `audio/music_norm.wav`, `audio/vo_norm/`: rebuilt by `tools/mix.py`. The music WAV needs its download again from `audio/music.json`.
- `remotion/public/` and `remotion/src/data/`: copies made by `tools/sync_assets.sh`.
- `raw/session.webm` (the recorder's full capture) and a duplicate `outputs/facts.json`.

Git ignores videos, audio binaries and renders (`promo/.gitignore`), so they stay on disk.
