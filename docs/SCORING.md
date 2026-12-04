# Scoring specification

Version: **1.0.0** (this document is the source of truth; `api/internal/scoring` implements it and every change to a number here bumps the version).

The engine is a pure, deterministic function:

```
Score(hour HourInput, profile ActivityProfile, tolerance Tolerance) → ScoreResult
```

No I/O, no clock, no randomness. Each `ScoreResult` carries `scoring_version`, the per-factor sub-scores, the caps that fired, and the rating label.

## 1. Inputs (one forecast hour)

| Field | Unit | Source (normalized) | Required |
|---|---|---|---|
| `apparent_c` | °C | feels-like temperature | yes |
| `precip_prob_pct` | 0–100 | precipitation probability | yes |
| `precip_mm` | mm/h | precipitation amount | yes |
| `wind_kmh` | km/h | 10 m sustained wind | yes |
| `gust_kmh` | km/h | 10 m wind gusts | yes |
| `uv_index` | index | UV index | yes |
| `weather_code` | WMO code | weather code | yes |
| `is_day` | bool | derived from sunrise/sunset | yes |
| `aqi_eu` | 0–500+ | European AQI (CAMS) | no (see §6) |

## 2. Activities

`walk`, `run`, `cycle`, `dining`. Each activity has a fixed profile (§3–§5). Users cannot edit curves; they only choose a **tolerance** (§7).

## 3. Factor curves

Each factor value is mapped to a sub-score `s ∈ [0, 100]` by a piecewise-linear curve `points = [(x0,y0), …, (xn,yn)]` with ascending `x`, clamped at both ends. Between points the value is linearly interpolated. `y` is the sub-score.

Sub-scores are rounded to the nearest integer after weighting (§4), not per factor.

### 3.1 Apparent temperature (°C) — not tolerance-scaled

| Activity | Points `(°C, score)` |
|---|---|
| walk | (−5, 0), (5, 100), (22, 100), (34, 0) |
| run | (−5, 0), (3, 100), (18, 100), (30, 0) |
| cycle | (−3, 0), (6, 100), (24, 100), (33, 0) |
| dining | (4, 0), (16, 100), (27, 100), (36, 0) |

### 3.2 Precipitation probability (%) — tolerance-scaled

| Activity | Points `(%, score)` |
|---|---|
| walk | (0, 100), (20, 100), (60, 0) |
| run | (0, 100), (15, 100), (50, 0) |
| cycle | (0, 100), (15, 100), (45, 0) |
| dining | (0, 100), (10, 100), (35, 0) |

### 3.3 Wind, 10 m sustained (km/h) — tolerance-scaled

| Activity | Points `(km/h, score)` |
|---|---|
| walk | (0, 100), (15, 100), (40, 0) |
| run | (0, 100), (18, 100), (40, 0) |
| cycle | (0, 100), (15, 100), (35, 0) |
| dining | (0, 100), (20, 100), (35, 0) |

### 3.4 UV index — not tolerance-scaled

| Activity | Points `(index, score)` |
|---|---|
| walk | (0, 100), (3, 100), (8, 50), (11, 0) |
| run | (0, 100), (3, 100), (7, 50), (10, 0) |
| cycle | (0, 100), (3, 100), (7, 50), (10, 0) |
| dining | (0, 100), (5, 100), (9, 40), (11, 0) |

### 3.5 European AQI — tolerance-scaled

| Activity | Points `(EAQI, score)` |
|---|---|
| walk | (0, 100), (20, 100), (60, 40), (100, 0) |
| run | (0, 100), (20, 100), (50, 40), (80, 0) |
| cycle | (0, 100), (20, 100), (50, 40), (80, 0) |
| dining | (0, 100), (40, 100), (80, 40), (100, 0) |

### 3.6 Daylight — not tolerance-scaled

This is a two-state factor, not a curve. `is_day = true` gives 100 for every activity. `is_day = false` gives the value below.

| Activity | Night value |
|---|---|
| walk | 60 |
| run | 70 |
| cycle | 30 |
| dining | 100 |

## 4. Weighting

```
raw   = Σ (w_i · s_i)  over factors with data
total = Σ  w_i         over factors with data
score = round(raw / total)
```

Missing factors are dropped and the rest are renormalized (§6).

| Factor | walk | run | cycle | dining |
|---|---|---|---|---|
| temperature | 0.25 | 0.25 | 0.20 | 0.30 |
| precipitation chance | 0.30 | 0.25 | 0.25 | 0.30 |
| wind | 0.20 | 0.15 | 0.25 | 0.20 |
| UV | 0.05 | 0.05 | 0.05 | 0.10 |
| air quality | 0.15 | 0.25 | 0.15 | 0.10 |
| daylight | 0.05 | 0.05 | 0.10 | 0.00 |

Each row sums to 1.00.

## 5. Hard caps (safety)

After the weighted score is computed, every rule below that matches applies `score = min(score, cap)`. The lowest cap wins. Caps are **never** scaled by tolerance.

| ID | Condition | Cap | Reason code | Label shown to user |
|---|---|---|---|---|
| C1 | `weather_code` ∈ {95, 96, 99} | 0 | `thunderstorm` | "Thunderstorm expected" |
| C2 | `gust_kmh` ≥ 60 | 20 | `strong_gusts` | "Strong gusts" |
| C3 | `precip_mm` ≥ 1.0 | 20 | `heavy_rain` | "Heavy rain" |
| C4 | 0.2 ≤ `precip_mm` < 1.0 | 45 | `light_rain` | "Light rain" |
| C5 | `weather_code` ∈ {56, 57, 66, 67, 71–77, 85, 86} | 25 | `snow_or_ice` | "Snow or freezing rain" |
| C6 | `weather_code` ∈ {45, 48} and activity ∈ {run, cycle} | 50 | `fog` | "Fog reduces visibility" |
| C7 | `apparent_c` ≥ 38 | 20 | `extreme_heat` | "Dangerous heat" |
| C8 | 80 ≤ `aqi_eu` < 100 | 30 | `poor_air` | "Poor air quality" |
| C9 | `aqi_eu` ≥ 100 | 10 | `very_poor_air` | "Very poor air quality" |

The rain and air-quality rules are bands, so at most one of C3/C4 and at most one of C8/C9 fires. When several caps fire, the result lists all of them in `reasons`, ordered by cap value ascending. The score is the lowest cap.

## 6. Missing data

- If `aqi_eu` is unavailable, the air-quality factor is dropped, C8 and C9 cannot fire, and the result is marked `partial = true` with reason `air_quality_unavailable`. The UI must display this.
- If any other required input is missing, the hour is not scored; the API returns it with `score = null` and reason `data_missing`.

## 7. Tolerance

Users choose one tolerance per activity.

| Tolerance | Multiplier `m` | Meaning |
|---|---|---|
| `strict` | 0.8 | Penalized sooner |
| `standard` | 1.0 | Default |
| `relaxed` | 1.25 | Accepts more before penalty |

`m` multiplies the **x coordinates** of every tolerance-scaled curve (§3.2, §3.3, §3.5). Example: for run wind with `relaxed`, points become (0, 100), (22.5, 100), (50, 0).

Tolerance does not change the caps in §5, the temperature curve, UV, or daylight.

## 8. Rating bands

| Score | Label | Color role |
|---|---|---|
| 80–100 | Great | success |
| 60–79 | Good | success-muted |
| 40–59 | Fair | warning |
| 20–39 | Poor | danger-muted |
| 0–19 | Avoid | danger |

The label is always displayed next to the number. Color is never the only signal (WCAG 1.4.1).

## 9. Good windows and best window

- **Good hour**: `score ≥ good_threshold`. Default `good_threshold = 60`.
- **Window**: a maximal run of consecutive good hours inside the 48-hour horizon.
- **Best window**: the window with the highest mean score. Ties go to the longer window, then the earlier one.
- **Summary**: the client formats the best window into the one-line summary, for example "Best time to walk: 6–9 PM". If there is no window, the summary reads "No good window in the next 48 hours".

The horizon starts at the current local hour, floored to the hour, in the location's IANA time zone.

## 10. Alerts

Alert rules (per user, per location, per activity):

- `min_score` ∈ {50, 60, 70, 80}, default 60
- `min_hours` ∈ {1, 2, 3, 4}, default 2

A window qualifies when it is a run of ≥ `min_hours` hours with `score ≥ min_score` that **has not ended yet and starts within the next 24 hours**. The "not ended yet" rule means a window already underway when the worker runs is still notified, so a 15-minute tick cannot skip it.

Deduplication (see ADR-0005):
- A window is notified at most once per subscription.
- A new window that overlaps an already-notified window for the same subscription, with the notified window ending within the last 48 hours, is treated as the same window and is not notified again.

Quiet hours: pushes are not sent during the user's quiet hours. The evaluator skips the window and retries on the next run, which sends it after quiet hours end if it has not started yet.

Rate limit: at most **4 alert pushes per user per UTC day**.

## 11. Versioning

Any change to a constant in this document, a curve, a cap, or a weight is a new `scoring_version`. Stored results carry the version. Old versions are kept as tests so historical scores stay reproducible.
