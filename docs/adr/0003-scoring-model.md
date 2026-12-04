# ADR-0003: Scoring model

- Status: Accepted
- Date: 2026-12-04

## Context

Users need a per-hour score that they can understand, that changes with their activity, and that is explainable. Alerts and the UI must agree on the same number, so the score is computed in one place. Results must be reproducible for support and for testing.

## Decision

A **deterministic, versioned model**:

1. Each factor (temperature, precipitation chance, wind, UV, air quality, daylight) is mapped to 0–100 by a piecewise-linear curve per activity.
2. The factors are combined by a weighted mean, with weights per activity.
3. **Hard safety caps** (thunderstorm, gusts, rain amount, poor air, snow, fog, extreme heat) limit the score. Caps are never relaxed by tolerance.
4. Users choose a tolerance (`strict`, `standard`, `relaxed`) that scales the wind, precipitation, and air-quality curves.

All constants are in `docs/SCORING.md` and in `api/internal/scoring`. The `scoring_version` is returned with every result.

## Consequences

- Every score has reasons (the caps that fired and the factors that lowered it), so "why" is always answerable.
- The model is easy to test with table-driven cases, including edge cases: rain at dawn, high AQI with low wind, sunset in the window.
- Expert calibration is needed. The defaults are reasoned starting points, not validated against user outcomes. Plan a calibration study after launch and bump the version when the numbers change.

## Alternatives considered

- **Machine learning on feedback**: no training data at launch and not explainable.
- **Weighted mean only, no caps**: a low-rain but thunderstorm hour could still score well. Unsafe.
- **Per-factor pass/fail**: loses the gradient that the timeline needs.
