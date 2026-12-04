import type { HourScore, Rating } from "@/api/types";

export const RATING_LABEL: Record<Rating, string> = {
  great: "Great",
  good: "Good",
  fair: "Fair",
  poor: "Poor",
  avoid: "Avoid",
};

// Screen-reader text for a score. A score is never conveyed by colour alone.
export function describeScore(score: number | null, rating: Rating | null): string {
  if (score === null || rating === null) return "No score, data unavailable";
  return `${RATING_LABEL[rating]}, ${score} out of 100`;
}

// The server sends local ISO times with an offset (for example 2026-12-05T20:00:00+05:30).
// The hour is read from the string so the display matches the place's time zone.
export function formatHour(iso: string): string {
  const h = Number(iso.slice(11, 13));
  const m = iso.slice(14, 16);
  const period = h >= 12 ? "PM" : "AM";
  const h12 = h % 12 === 0 ? 12 : h % 12;
  return m === "00" ? `${h12} ${period}` : `${h12}:${m} ${period}`;
}

export function formatDay(iso: string): string {
  return iso.slice(0, 10);
}

// Time of a fetch, in the device's clock, for "Updated 3:05 PM" text.
export function formatFetchedAt(iso: string): string {
  const d = new Date(iso);
  return d.toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" });
}

// The hour range a window covers: "8 PM to 11 PM" (end is exclusive, so the last covered hour is one earlier).
export function formatWindowRange(start: string, end: string): string {
  return `${formatHour(start)} to ${formatHour(end)}`;
}

export function hourLabel(h: HourScore): string {
  const reason = h.reasons.map((r) => r.message).join(". ");
  const base = `${formatHour(h.time)}: ${describeScore(h.score, h.rating)}`;
  return reason ? `${base}. ${reason}` : base;
}
