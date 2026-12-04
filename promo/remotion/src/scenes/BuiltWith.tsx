import React from "react";
import { Scene, SafeSquare } from "../components/Scene";
import { VoCaption } from "../components/VoCaption";
import { beatById } from "../timing";
import { colors } from "../theme";

// Beat 5, 33 to 37 s: stack names. Every name here has a source in promo/facts.json (F-21, F-23, F-25, F-26).
const STACK = ["Expo", "React Native", "Go", "PostgreSQL", "Redis", "Open-Meteo"];

export const BuiltWith: React.FC<{ reducedMotion: boolean }> = ({ reducedMotion }) => {
  const beat = beatById("b5-built-with");
  return (
    <Scene bg={colors.bg} enter="whip" reducedMotion={reducedMotion}>
      <SafeSquare>
        <div
          style={{
            position: "absolute",
            left: 0,
            right: 0,
            top: 110,
            textAlign: "center",
            fontSize: 96,
            fontWeight: 800,
            letterSpacing: -2,
            color: colors.primary,
          }}
        >
          Built with
        </div>
        <div
          style={{
            position: "absolute",
            left: 80,
            right: 80,
            top: 300,
            display: "grid",
            gridTemplateColumns: "1fr 1fr",
            gap: 28,
          }}
        >
          {STACK.map((name) => (
            <div
              key={name}
              style={{
                height: 124,
                boxSizing: "border-box",
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
                borderRadius: 24,
                background: colors.surface,
                border: `2px solid ${colors.border}`,
                fontSize: 40,
                fontWeight: 700,
                color: colors.textPrimary,
              }}
            >
              {name}
            </div>
          ))}
        </div>
        <div
          style={{
            position: "absolute",
            left: 0,
            right: 0,
            top: 830,
            textAlign: "center",
            fontSize: 26,
            color: colors.textTertiary,
          }}
        >
          Weather data by Open-Meteo.com
        </div>
        <VoCaption beatId={beat.id} parentStartSec={beat.start} />
      </SafeSquare>
    </Scene>
  );
};
