import { describeScore, formatHour, formatWindowRange, hourLabel } from "@/lib/score";
import { isValidClock } from "@/lib/time";
import type { HourScore } from "@/api/types";

describe("formatHour reads the place's local hour from the server string", () => {
  it.each([
    ["2026-12-05T00:00:00+05:30", "12 AM"],
    ["2026-12-05T09:00:00+05:30", "9 AM"],
    ["2026-12-05T12:00:00+05:30", "12 PM"],
    ["2026-12-05T20:30:00+05:30", "8:30 PM"],
    ["2026-12-05T23:00:00+05:30", "11 PM"],
  ])("%s -> %s", (iso, label) => {
    expect(formatHour(iso)).toBe(label);
  });
});

it("formats a window range with an exclusive end", () => {
  expect(formatWindowRange("2026-12-05T20:00:00+05:30", "2026-12-06T02:00:00+05:30")).toBe("8 PM to 2 AM");
});

it("describes a score with its rating word, not colour", () => {
  expect(describeScore(85, "great")).toBe("Great, 85 out of 100");
  expect(describeScore(null, null)).toBe("No score, data unavailable");
});

it("labels an hour with its reasons for screen readers", () => {
  const h: HourScore = {
    time: "2026-12-05T20:00:00+05:30", score: 42, rating: "fair", partial: false,
    reasons: [{ code: "wind", message: "Wind is strong" }, { code: "rain", message: "Rain likely" }],
    factors: null, sunrise: "", sunset: "",
  };
  expect(hourLabel(h)).toBe("8 PM: Fair, 42 out of 100. Wind is strong. Rain likely");
});

it.each([
  ["22:30", true],
  ["00:00", true],
  ["23:59", true],
  ["24:00", false],
  ["7:00", false],
  ["12:60", false],
])("quiet-hours clock %s valid=%s", (v, ok) => {
  expect(isValidClock(v)).toBe(ok);
});
