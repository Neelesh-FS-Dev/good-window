import React from "react";
import { colors } from "../theme";

// Smaller caption at the bottom of the square. Text is the beat's narration line (English).
// Line breaks come from the script ("\n"), so the caption matches captions.srt line for line.
export const Caption: React.FC<{ text: string; tone?: "light" | "dark" }> = ({ text, tone = "light" }) => (
  <div
    style={{
      position: "absolute",
      left: 80,
      right: 80,
      bottom: 56,
      display: "flex",
      justifyContent: "center",
    }}
  >
    <div
      style={{
        background: tone === "light" ? colors.surface : colors.primaryPressed,
        color: tone === "light" ? colors.textPrimary : colors.textOnPrimary,
        borderRadius: 16,
        padding: "18px 28px",
        fontSize: 34,
        lineHeight: 1.3,
        fontWeight: 500,
        textAlign: "center",
        maxWidth: 920,
        whiteSpace: "pre-line",
        boxShadow: "0 6px 20px rgba(15, 27, 36, 0.12)",
      }}
    >
      {text}
    </div>
  </div>
);
