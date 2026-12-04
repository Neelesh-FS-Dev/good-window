# Good Window promo: storyboard

**Status: draft.** The final renders are blocked. Two inputs are missing: `LIVE_WEB_URL` (a public URL for the running web app, needed for the live recording in beat 3) and a public app link (needed for the end card). Everything else is built and checked. See "Blocked" at the end.

- Target length: 40 s (range 30 to 50).
- Measured length: **41.892 s** (`promo/timeline.json`). Difference from target: +1.9 s, within the 3 s limit.
- Voice: `hi-IN-MadhurNeural`, rate +0%. Lines are in `promo/script/beats.json`.
- Format: 1080 x 1350 (4:5) and 1920 x 1080 (16:9). All key content sits in the central 1080 x 1080 square.
- Palette (from `design/tokens.json` and the icon): teal `#075E75` as the primary, sun `#F8EDCC` as the accent, neutrals `#F5F8FA` and `#0F1B24`.
- Font: Inter (Latin). No Devanagari text, so Noto Sans Devanagari is not used.

## Shot list

Times are measured. Each beat's length is the larger of its on-screen minimum and its measured voice line plus 0.15 s lead and 0.30 s tail.

| # | Time (s) | On screen | Cursor action | Text on screen | Voiceover (Hinglish) | Sound cue | Facts |
|---|---|---|---|---|---|---|---|
| 1 | 0.00 to 3.00 | App icon blooms in (spring from 72% to 100%, opacity from 40%), then the "Good Window" wordmark | None | Good Window | (none) | Rising tone, starts on frame 0 | F-27, F-28 |
| 2 | 3.00 to 6.09 | Large headline on the light background, whip-in from the right | None | Mausam kab theek hoga? | Mausam kab theek hoga? (voice 3.15 to 5.79) | Whoosh on frame 0 of the cut | Problem line (framing, no claim) |
| 3 | 6.09 to 12.09 | **Live flow 1, add a place.** Places screen, then Add a place, then a search for Pune, then a result tap, then the forecast opens | Real taps, planned: "Add a place" button, search field (type "Pune"), first result. Each tap is an eased curve, a 150 ms hover, then a click | 1/3 Add a place: search, then pick a result | Pehle ek jagah save karo. City search karo. (voice 6.24 to 11.18) | Whoosh on frame 0. Click on each click frame | F-13, F-14 |
| 4 | 12.09 to 18.09 | **Live flow 2, forecast.** The "Best window" card, then the Run, Cycle, Outdoor dining and Walk tabs | Real taps on the tabs, 900 ms apart | 2/3 48-hour forecast, one score per activity | Walk, run, cycle, dining: har ek ka alag score. (voice 12.24 to 16.99) | Whoosh on frame 0. Click on each tap | F-01, F-02, F-03 |
| 5 | 18.09 to 24.09 | **Live flow 3, alert.** "Alerts for Pune", then "Alert me for Walking", then "Alert created for walking." | Real taps: the Alerts button, then the Walking alert button | 3/3 Alerts for a place, per activity | Phir alert set karo, us activity ke liye. (voice 18.24 to 22.30) | Whoosh on frame 0. Click on each tap | F-10, F-11 |
| 6 | 24.09 to 34.90 | **Features.** Three cards enter 0.1 s apart. The narrated card is highlighted. Icons: rating bars, a tray with a down arrow, a bell | None | Teen cheezein. Card 1: Score ke saath label / Great, Good, Fair, Poor, Avoid. Card 2: Offline bhi / Last saved forecast phone pe rehta hai. Card 3: Ek window, ek alert / Ek good window ka alert dobara nahi. | Score ke saath label. (24.24 to 26.74) / Offline: last forecast dikhta hai. (27.19 to 31.19) / Ek window, ek alert. (31.64 to 34.60) | Whoosh on frame 0 | F-03, F-04, F-09, F-10 |
| 7 | 34.90 to 38.59 | **Built with.** Six chips: Expo, React Native, Go, PostgreSQL, Redis, Open-Meteo, with the attribution line | None | Kis se bana hai? Weather data by Open-Meteo.com | Expo aur Go se bana hai. (voice 35.05 to 38.29) | Whoosh on frame 0 | F-21, F-23, F-25, F-26 |
| 8 | 38.59 to 41.89 | **End card.** Teal background, logo, "Good Window", repo link. App link line appears only when `promo/config.json` has one | None | Good Window, github.com/Neelesh-FS-Dev/good-window | Code GitHub pe hai. (voice 38.74 to 41.59) | Chime on frame 0. The end card fades in (no whoosh) | Repo verified public (gh) |

**Transitions:** whip-pan slides (0.35 s, slide plus blur) on each cut into beats 2 to 7; fade (0.4 s) into the end card. Reduced motion replaces whip-pans with fades and removes the ripple and press scale.

**Cursor:** the recorder logs each move and click to `promo/cursor-path.json`. Remotion draws the cursor from that file, with an expanding ripple on each click and a slight press scale on the tapped element's box. Clicks are placed on the frame where the cursor clicks. **Not recorded yet**, so beat 3 to 5 currently shows a DRAFT slate, not footage, and the cursor table is empty.

## Differences from the brief's beat times

The brief's times were a guide. The Hindi voice at +0% reads about 9 characters per second, so the lines had to be short. Measured beats:

| Beat | Brief | Measured |
|---|---|---|
| Logo | 0 to 3 | 0.00 to 3.00 |
| Hook | 3 to 7 | 3.00 to 6.09 |
| Live app | 7 to 26 | 6.09 to 24.09 |
| Features | 26 to 33 | 24.09 to 34.90 |
| Built with | 33 to 37 | 34.90 to 38.59 |
| CTA | 37 to 40 | 38.59 to 41.89 |

The first draft of the script measured 71.3 s, outside the 3 s limit. It was rewritten and regenerated, which brought it to 41.9 s.

## Claims

Every claim in the voiceover and on-screen text maps to an entry in `promo/facts.json`. `promo/tools/check_claims.py` checks this: 10 beats, 19 references, all resolved, and no unsupported words.

Claims deliberately left out, because `facts.json` marks them as limits: store availability, real-device testing, push delivery, a public launch, the app link, end-to-end tests, and the load-test numbers.

## Blocked

1. **`LIVE_WEB_URL` is missing.** The brief's recorder needs a public URL for the running web app. The README says the video is "blocked on a public live link", and the web build only runs on localhost. Without it, nothing has been recorded. `promo/tools/record.mjs` exits with a clear message until the URL is set.
2. **No public app link.** The end card and LinkedIn post need one. `promo/config.json` holds it (`app_link`, currently `null`). The final render refuses to run until it's set (`FINAL=1`).
3. **No music.** Pixabay Music and the YouTube Audio Library were not reachable from the build machine. No track was added, so there is no music bed.
