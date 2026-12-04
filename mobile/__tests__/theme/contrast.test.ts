import tokens from "../../../design/tokens.json";

type Pair = { name: string; fg: string; bg: string; min: number };

// WCAG 2.x relative luminance and contrast ratio.
function channel(c: number): number {
  const s = c / 255;
  return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
}
function luminance(hex: string): number {
  const h = hex.replace("#", "").slice(0, 6);
  const [r, g, b] = [0, 2, 4].map((i) => channel(parseInt(h.slice(i, i + 2), 16)));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}
export function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

function pairsFor(name: "light" | "dark"): Pair[] {
  const t = tokens.themes[name];
  const text: Pair[] = [
    { name: "textPrimary on background", fg: t.textPrimary, bg: t.background, min: 4.5 },
    { name: "textPrimary on surface", fg: t.textPrimary, bg: t.surface, min: 4.5 },
    { name: "textSecondary on surface", fg: t.textSecondary, bg: t.surface, min: 4.5 },
    { name: "textTertiary on surface", fg: t.textTertiary, bg: t.surface, min: 4.5 },
    { name: "textTertiary on surfaceMuted", fg: t.textTertiary, bg: t.surfaceMuted, min: 4.5 },
    { name: "textOnPrimary on primary", fg: t.textOnPrimary, bg: t.primary, min: 4.5 },
    { name: "danger on surface", fg: t.danger, bg: t.surface, min: 4.5 },
  ];
  // Non-text UI needs 3:1 (WCAG 1.4.11).
  const ui: Pair[] = [
    { name: "primary on surface (UI)", fg: t.primary, bg: t.surface, min: 3 },
    { name: "focusRing on background", fg: t.focusRing, bg: t.background, min: 3 },
    // "border" is a decorative divider and has no requirement. Form outlines use borderInput.
    { name: "borderInput on surface", fg: t.borderInput, bg: t.surface, min: 3 },
    { name: "scoreBestRing on surface", fg: t.scoreBestRing, bg: t.surface, min: 3 },
  ];
  const scores: Pair[] = (["scoreGreat", "scoreGood", "scoreFair", "scorePoor", "scoreAvoid"] as const).map((k) => ({
    name: `${k} fg on bg`,
    fg: t[k].fg,
    bg: t[k].bg,
    min: 4.5,
  }));
  return [...text, ...ui, ...scores];
}

describe.each(["light", "dark"] as const)("%s theme meets WCAG AA", (theme) => {
  it.each(pairsFor(theme))("$name", ({ fg, bg, min }) => {
    expect(contrast(fg, bg)).toBeGreaterThanOrEqual(min);
  });
});

it("has no pair missing from the theme (every score rating has both colours)", () => {
  for (const theme of ["light", "dark"] as const) {
    for (const k of ["scoreGreat", "scoreGood", "scoreFair", "scorePoor", "scoreAvoid"] as const) {
      expect(tokens.themes[theme][k].fg).toMatch(/^#[0-9A-Fa-f]{6}/);
      expect(tokens.themes[theme][k].bg).toMatch(/^#[0-9A-Fa-f]{6}/);
    }
  }
});
