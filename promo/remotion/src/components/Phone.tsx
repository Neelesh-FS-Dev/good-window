import React from "react";
import { AbsoluteFill, OffthreadVideo, staticFile } from "remotion";
import { colors, viewport } from "../theme";

// A phone-shaped frame around the live recording. Until a recording exists for a flow, the
// screen shows a clearly labelled slate (DRAFT only). The slate never stands in for real footage.
export const PHONE_HEIGHT = 760;
export const PHONE_WIDTH = Math.round((PHONE_HEIGHT * viewport.width) / viewport.height);

export const Phone: React.FC<{
  clip: string | null; // file under public/raw, or null when no recording exists yet
  slateTitle: string;
  slateSteps: string[];
  children?: React.ReactNode; // overlays drawn on top of the screen (cursor)
}> = ({ clip, slateTitle, slateSteps, children }) => {
  const bezel = 14;
  return (
    <div
      style={{
        position: "absolute",
        left: (1080 - PHONE_WIDTH - bezel * 2) / 2,
        top: 150,
        width: PHONE_WIDTH + bezel * 2,
        height: PHONE_HEIGHT + bezel * 2,
        borderRadius: 52,
        background: "#0E1419",
        padding: bezel,
        boxShadow: "0 18px 40px rgba(15, 27, 36, 0.25)",
      }}
    >
      <div
        style={{
          position: "relative",
          width: PHONE_WIDTH,
          height: PHONE_HEIGHT,
          borderRadius: 40,
          overflow: "hidden",
          background: colors.bg,
        }}
      >
        {clip ? (
          <OffthreadVideo src={staticFile(`raw/${clip}`)} style={{ width: "100%", height: "100%", objectFit: "cover" }} muted />
        ) : (
          <AbsoluteFill style={{ background: colors.surface, padding: 32, justifyContent: "center" }}>
            <div style={{ fontSize: 26, fontWeight: 700, color: colors.textPrimary, marginBottom: 16 }}>{slateTitle}</div>
            <div style={{ fontSize: 22, color: colors.textSecondary, marginBottom: 18 }}>
              DRAFT: live recording not made yet
            </div>
            <ol style={{ margin: 0, paddingLeft: 26, fontSize: 22, color: colors.textSecondary, lineHeight: 1.45 }}>
              {slateSteps.map((s) => (
                <li key={s}>{s}</li>
              ))}
            </ol>
          </AbsoluteFill>
        )}
        {children}
      </div>
    </div>
  );
};
