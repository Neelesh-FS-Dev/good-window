import React from "react";
import { Img, interpolate, spring, staticFile, useCurrentFrame, useVideoConfig } from "remotion";
import { Scene, SafeSquare } from "../components/Scene";
import { colors } from "../theme";

// Beat 1, 0 to 3 s: app icon blooms in, then the wordmark. The rising tone is in the audio mix.
export const Logo: React.FC<{ reducedMotion: boolean }> = ({ reducedMotion }) => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const clamp = { extrapolateLeft: "clamp", extrapolateRight: "clamp" } as const;

  // Bloom: a spring from 72% to 100% with a small overshoot, in step with the rising tone.
  const bloom = spring({ frame, fps, config: { damping: 11, stiffness: 150, mass: 0.9 } });
  const iconScale = reducedMotion ? 1 : interpolate(bloom, [0, 1], [0.72, 1]);
  // Starts at 40% so the first frame is never blank; the bloom takes it to full opacity.
  const iconOpacity = interpolate(frame, [0, Math.round(0.35 * fps)], [0.4, 1], clamp);
  const glow = interpolate(frame, [0, Math.round(1.2 * fps)], [0.25, 0.55], clamp);

  const wordStart = Math.round(0.6 * fps);
  const wordOpacity = interpolate(frame, [wordStart, wordStart + Math.round(0.4 * fps)], [0, 1], clamp);
  const wordY = reducedMotion ? 0 : interpolate(frame, [wordStart, wordStart + Math.round(0.4 * fps)], [18, 0], clamp);

  return (
    <Scene bg={colors.bg} enter="none" reducedMotion={reducedMotion}>
      <SafeSquare>
        <div
          style={{
            position: "absolute",
            left: 230,
            top: 150,
            width: 620,
            height: 620,
            borderRadius: "50%",
            background: `radial-gradient(circle, ${colors.accent} 0%, rgba(248,237,204,0) 70%)`,
            opacity: glow,
          }}
        />
        <Img
          src={staticFile("brand/icon.png")}
          style={{
            position: "absolute",
            left: 340,
            top: 230,
            width: 400,
            height: 400,
            borderRadius: 96,
            transform: `scale(${iconScale})`,
            opacity: iconOpacity,
            boxShadow: "0 24px 50px rgba(7, 94, 117, 0.28)",
          }}
        />
        <div
          style={{
            position: "absolute",
            left: 0,
            right: 0,
            top: 700,
            textAlign: "center",
            fontSize: 96,
            fontWeight: 800,
            letterSpacing: -2,
            color: colors.primary,
            opacity: wordOpacity,
            transform: `translateY(${wordY}px)`,
          }}
        >
          Good Window
        </div>
      </SafeSquare>
    </Scene>
  );
};
