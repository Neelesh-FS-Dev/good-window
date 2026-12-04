import React from "react";
import { interpolate, useCurrentFrame, useVideoConfig } from "remotion";
import { Scene, SafeSquare } from "../components/Scene";
import { colors } from "../theme";
import { beatById } from "../timing";

// Beat 2, 3 to 7 s: the hook line, large type. The line is also the caption, so no caption is shown below it.
export const Hook: React.FC<{ reducedMotion: boolean }> = ({ reducedMotion }) => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const line = beatById("b2-hook").vo ?? "";
  const dur = Math.round(0.3 * fps);
  const opacity = interpolate(frame, [0, dur], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  const y = reducedMotion ? 0 : interpolate(frame, [0, dur], [28, 0], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });

  return (
    <Scene bg={colors.bg} enter="whip" reducedMotion={reducedMotion}>
      <SafeSquare>
        <div
          style={{
            position: "absolute",
            inset: 0,
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            padding: "0 90px",
          }}
        >
          <div
            style={{
              fontSize: 104,
              fontWeight: 800,
              lineHeight: 1.04,
              letterSpacing: -3,
              color: colors.primary,
              textAlign: "center",
              opacity,
              whiteSpace: "pre-line",
              transform: `translateY(${y}px)`,
            }}
          >
            {line}
          </div>
        </div>
      </SafeSquare>
    </Scene>
  );
};
