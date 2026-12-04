# Good Window promo: storyboard

**Status: final renders done, 2026-12-04.** `outputs/final-1080x1350.mp4` and `outputs/final-1920x1080.mp4`, with `outputs/thumbnail.png`. The end card links to the public GitHub repo, because no public app URL exists. The live-app footage was recorded from localhost, which the user approved for this build. Open items are under "Status and open items" at the end.

- **Voice:** neural, `en-US-AndrewMultilingualNeural`, rate -5%, through edge-tts 7.4.2. One file per line, each measured with ffprobe. Loudness -15.1 to -16.0 LUFS and peaks -3.0 to -5.4 dBFS.
- **Captions:** on, timed to each spoken line, with the same words as the voice.
- **Language:** English.
- **Length:** 42.867 s (`promo/timeline.json`). The draft MP4s are 42.88 s (30 fps container rounding). Target 40 s, limit +/-3 s. See "Differences from the brief's beat times".
- **Formats:** 1080 x 1350 (4:5) and 1920 x 1080 (16:9). Key content sits in the central 1080 x 1080 square, and both drafts pass the crop check.
- **Palette** (from `design/tokens.json` and the app icon): teal `#075E75` primary, sun `#F8EDCC` accent, background `#F5F8FA`, text `#0F1B24`, ground `#E3F2D6`.
- **Font:** Inter (SIL OFL 1.1).

## Live app footage

- **Source: localhost.** The web build and the API both ran on this machine. This is not a public deployment, and it is not a recording on a phone or device.
- **Web build:** `npx expo export -p web` from `mobile/`, with `EXPO_PUBLIC_API_URL=http://localhost:8091` set on the command line (`mobile/.env.local` was not changed). Served at `http://localhost:8092`.
- **API:** `api/` in the repo's Docker Compose stack, with its own Postgres 16 and Redis 7 containers. The API's host port is 8091, not the file's 8090, because 8090 was in use by another local project. The override that does this is a file outside the repo, and CORS allows `http://localhost:8092`.
- **Recorder:** `promo/tools/record.mjs` with Playwright Chromium, 390 x 844 viewport at 2x, run 2026-12-04 with `LIVE_WEB_URL=http://localhost:8092`.
- **Click sync:** `check_sync.py` passed. Median offset -0.053 s, worst 0.070 s. The correction is applied in `cursor-path.json`.
- **Clips** (`promo/raw/`): flow 1 is 8.40 s, flow 2 is 7.97 s, flow 3 is 3.50 s.
- **Loading state in the clip:** the forecast screen shows its loading skeleton just before the data arrives, around 14 s in the draft. That is the app's own state, and it is in the recording.

## Shot list

Times are on the timeline. "Voice" is the spoken line, and its caption runs for the same time. Voice times include the 0.15 s lead.

| # | Time (s) | On screen | Cursor | Voice and caption | Sound cue | Facts |
|---|---|---|---|---|---|---|
| 1 | 0.00 to 2.50 | App icon blooms in (spring from 72%, opacity from 40%), then the "Good Window" wordmark | None | none (silent) | Rising tone from frame 0 | F-27, F-28 |
| 2 | 2.50 to 7.40 | Large hook line, whip-in from the right | None | 2.65 to 7.09 s: Planning a walk or a run? / Not sure when the weather is right? | Whoosh on frame 0 | core_message, hook_problem |
| 3 | 7.40 to 15.90 | **Live flow 1, add a place.** Title "1/3 Add a place: search, then pick a result". Clip 8.40 s, last frame held to the beat end | Recorded: "Add a place", the search field, "Pune" typed, the first result | 7.55 to 11.32 s: Add a place, search for your city, / and pick a result. | Whoosh on frame 0; click on each recorded click | F-13 |
| 4 | 15.90 to 23.90 | **Live flow 2, forecast.** Title "2/3 48-hour forecast, one score per activity". Clip 7.97 s | Recorded: Run, Cycle, Outdoor dining, Walk tabs, 900 ms apart | 16.05 to 20.63 s: Each hour gets a score / for walk, run, cycle or dining. | Whoosh on frame 0; click on each tap | F-01, F-02, F-03 |
| 5 | 23.90 to 27.93 | **Live flow 3, alert.** Title "3/3 Alerts for a place, per activity". Clip 3.50 s; its last frame ("Alert created for walking.") holds for 0.43 s | Recorded: "Alerts for Pune", then "Alert me for walking" | 24.05 to 27.63 s: Set an alert for one activity / at one place. | Whoosh on frame 0; click on each tap | F-10, F-11 |
| 6 | 27.93 to 30.27 | **Features.** Heading "What it does". Card 1 "Scores with labels" (rating icon) enters first | None | 28.08 to 29.96 s: Every score has a label. | Whoosh on frame 0 of the section | F-03, F-04 |
| 7 | 30.27 to 34.03 | Card 2 "Works offline" (offline icon) | None | 30.42 to 33.71 s: Offline, the last forecast still shows. | none (cards stagger 0.1 s) | F-09 |
| 8 | 34.03 to 36.37 | Card 3 "One window, one alert" (bell icon) | None | 34.18 to 36.06 s: One good window, one alert. | none (cards stagger 0.1 s) | F-10 |
| 9 | 36.37 to 40.37 | **Built with.** Six chips: Expo, React Native, Go, PostgreSQL, Redis, Open-Meteo; attribution "Weather data by Open-Meteo.com" | None | 36.52 to 39.47 s: Built with Expo, React Native and Go. | Whoosh on frame 0 | F-21, F-23, F-25, F-26 |
| 10 | 40.37 to 42.87 | **End card.** Teal background, app icon with a cream ring, "Good Window", and the public GitHub repo link (`repo_url`). No app line, because no public app URL exists | None | 40.52 to 42.39 s: The code is on GitHub. | Chime on frame 0 (no whoosh) | project.repo_url (repo verified public) |

**Transitions:** whip-pan slides (0.35 s, slide plus blur) into shots 2 to 6 and 9. The end card starts on its teal background with no fade from the page colour; its logo and wordmark fade in over 0.4 s. Reduced motion replaces whip-pans with fades and removes the ripple and press scale.

**Cursor:** the recorder logs each move and click to `promo/cursor-path.json`. Remotion draws the cursor from that file, with a ripple on each click and a slight press on the tapped element. The cursor appears in shots 3 to 5.

**Music:** Crimson Anthem, from the Kaino Free Asset Library (CC0 1.0, as stated on kaino.dev/library/music). Acoustic folk, cheerful, 96 BPM, 90 s. Downloaded 2026-12-04 as WAV. It is mixed at -22 LUFS and ducked by 10 dB (to about -32 LUFS) under each spoken line, with 0.25 s ramps. **The build cannot listen to audio, so the track was chosen from the library's listing (mood, tempo, length, licence). Listen to the final before publishing.** Record: `audio/music.json`.

**Mix:** `audio/mix.wav` is 42.867 s, with 9 voice lines, 17 sound cues (9 clicks) and the music. Integrated loudness -17.3 LUFS, peak -2.9 dBFS.

## Captions

Nine captions, one per spoken line, at most two lines each. The longest line is 35 characters (limit 41). The fastest reading speed is 14.4 characters per second (limit 17). The text is in `captions.srt` and `captions.vtt`, generated from the timeline by `tools/captions.py`. Copies are in `outputs/`.

## Claims

Every claim maps to an entry in `promo/facts.json`. `promo/tools/check_claims.py`: 10 beats, 23 fact references, all resolved, and no unsupported words. Claims deliberately left out, because `facts.json` marks them as limits: store availability, real-device testing, push delivery, a public launch, a public app link, end-to-end tests, and the load-test numbers.

## Differences from the brief's beat times

| Section | Brief | Measured |
|---|---|---|
| Logo | 0 to 3 s | 0.00 to 2.50 s |
| Hook | 3 to 7 s | 2.50 to 7.40 s |
| Live app | 7 to 26 s | 7.40 to 27.93 s |
| Features | 26 to 33 s | 27.93 to 36.37 s |
| Built with | 33 to 37 s | 36.37 to 40.37 s |
| End card | 37 to 40 s | 40.37 to 42.87 s |

The total is 42.87 s, 2.87 s over the target and within the 3 s limit. The live-app beats are set by their recordings and voice lines (8.5 s, 8.0 s and 4.03 s). The logo and end card minimums were cut to 2.5 s to keep the total under the limit. To get closer to 40 s, shorten the hook line (about 0.9 s), or re-record the flows with shorter pauses.

## Status and open items

Nothing blocks the final renders now. The FINAL guard (`FINAL=1 tools/sync_assets.sh`) passes.

**Decisions made on 2026-12-04**

1. **Link.** No public app URL exists, so the end card and the LinkedIn post link to the public GitHub repo (`repo_url`, `https://github.com/Neelesh-FS-Dev/good-window`). `app_link` stays `null`, and the FINAL guard now accepts `repo_url` in its place (`tools/sync_assets.sh`). The end card shows no app line, and the LinkedIn post has no "App" line.
2. **Music.** Crimson Anthem by Kaino (CC0 1.0). Pixabay Music returned HTTP 403 from the build machine, and the YouTube Audio Library needs a Google sign-in, so the track comes from kaino.dev.

**Open items**

1. **Music not auditioned.** The build cannot listen to audio. Listen to both finals before publishing. If the track does not suit the cut, replace it (record the new source in `audio/music.json`), then rerun `tools/mix.py` and the two renders.
2. **Footage source.** The clips are from localhost (the web build and the local API), not a public deployment, and not from a phone or device. They show the web build in a desktop browser at 390 x 844. Not tested on iOS or Android.
3. **Loading state.** In flow 1, the forecast screen shows a loading skeleton just before the data arrives, around 14 s in the final. It is the app's own state. It can be trimmed if it reads badly.
