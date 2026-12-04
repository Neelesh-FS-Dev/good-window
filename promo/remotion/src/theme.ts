// Colours are taken from design/tokens.json (light theme) and from the app icon's pixels.
// Primary teal and accent sun only; everything else is neutral.
export const colors = {
  primary: "#075E75", // tokens.themes.light.primary, icon sky
  primaryPressed: "#054A5C",
  accent: "#F8EDCC", // icon sun; equals tokens scoreFair.bg
  ground: "#E3F2D6", // icon ground; equals tokens scoreGood.bg
  bg: "#F5F8FA", // tokens background
  surface: "#FFFFFF", // tokens surface
  textPrimary: "#0F1B24", // tokens textPrimary
  textSecondary: "#3F5160", // tokens textSecondary
  textTertiary: "#56656F", // tokens textTertiary
  border: "#C9D5DD", // tokens border
  textOnPrimary: "#FFFFFF",
};

export const fontFamily = "Inter, 'Helvetica Neue', Arial, sans-serif";

// The live-app phone mockup shows a 390 x 844 viewport (the recording size from the brief).
export const viewport = { width: 390, height: 844 };
