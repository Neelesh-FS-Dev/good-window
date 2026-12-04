import React from "react";
import { AbsoluteFill, Easing, interpolate, staticFile, useCurrentFrame, useVideoConfig } from "remotion";
import { FPS } from "../timing";
import { fontFamily } from "../theme";

export type Enter = "whip" | "fade" | "none";

// Font faces for Inter (Latin, 400/600/700/800). The files are copied from @fontsource/inter.
export const FontFaces: React.FC = () => (
  <style>{`
    @font-face { font-family: 'Inter'; font-weight: 400; src: url('${staticFile("fonts/inter-latin-400-normal.woff2")}') format('woff2'); }
    @font-face { font-family: 'Inter'; font-weight: 600; src: url('${staticFile("fonts/inter-latin-600-normal.woff2")}') format('woff2'); }
    @font-face { font-family: 'Inter'; font-weight: 700; src: url('${staticFile("fonts/inter-latin-700-normal.woff2")}') format('woff2'); }
    @font-face { font-family: 'Inter'; font-weight: 800; src: url('${staticFile("fonts/inter-latin-800-normal.woff2")}') format('woff2'); }
  `}</style>
);

// One scene. Full-frame background, so the 4:5 and 16:9 crops both get colour outside the square.
// enter="whip": a 0.35 s whip-pan in (slide plus motion blur). With reducedMotion it becomes a fade.
export const Scene: React.FC<{
  bg: string;
  enter: Enter;
  reducedMotion: boolean;
  children: React.ReactNode;
}> = ({ bg, enter, reducedMotion, children }) => {
  const frame = useCurrentFrame();
  const { fps, width } = useVideoConfig();

  let translate = 0;
  let blur = 0;
  let opacity = 1;

  if (enter === "whip" && !reducedMotion) {
    const dur = Math.round(0.35 * fps);
    const p = interpolate(frame, [0, dur], [0, 1], {
      extrapolateLeft: "clamp",
      extrapolateRight: "clamp",
      easing: Easing.out(Easing.cubic),
    });
    translate = (1 - p) * width * 0.18;
    blur = (1 - p) * 14;
  } else if (enter === "fade" || enter === "whip") {
    // Fade is the end-card transition, and the reduced-motion replacement for whip-pans.
    const dur = Math.round(0.4 * fps);
    opacity = interpolate(frame, [0, dur], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  }

  return (
    <AbsoluteFill
      style={{
        background: bg,
        fontFamily,
        transform: translate ? `translateX(${translate}px)` : undefined,
        filter: blur > 0.05 ? `blur(${blur}px)` : undefined,
        opacity,
      }}
    >
      {children}
    </AbsoluteFill>
  );
};

// The central 1080 x 1080 square. Key content goes here so both crops work.
export const SafeSquare: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { width, height } = useVideoConfig();
  const size = 1080;
  return (
    <div
      style={{
        position: "absolute",
        left: (width - size) / 2,
        top: (height - size) / 2,
        width: size,
        height: size,
      }}
    >
      {children}
    </div>
  );
};
