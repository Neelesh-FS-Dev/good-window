import React from "react";
import { interpolate, useCurrentFrame, useVideoConfig } from "remotion";
import { Scene, SafeSquare } from "../components/Scene";
import { VoCaption } from "../components/VoCaption";
import { BellIcon, OfflineIcon, RatingIcon } from "../components/Icons";
import { beatById } from "../timing";
import { colors } from "../theme";

// Beat 4, 26 to 33 s: three cards with icon, title and one line. Cards enter 0.1 s apart.
// The card being narrated is highlighted. Card text comes from beats.json (card.title, card.line).
const CARD_BEATS = ["b4a-card-score", "b4b-card-offline", "b4c-card-window"] as const;
const ICONS = [RatingIcon, OfflineIcon, BellIcon];

export const Features: React.FC<{ reducedMotion: boolean; startSec: number }> = ({ reducedMotion, startSec }) => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const t = startSec + frame / fps;
  const clamp = { extrapolateLeft: "clamp", extrapolateRight: "clamp" } as const;

  const starts = CARD_BEATS.map((id) => beatById(id).start);
  let active = 0;
  starts.forEach((s, i) => {
    if (t >= s) active = i;
  });

  const stagger = Math.round(0.1 * fps);
  const enter = Math.round(0.3 * fps);

  return (
    <Scene bg={colors.bg} enter="whip" reducedMotion={reducedMotion}>
      <SafeSquare>
        <div
          style={{
            position: "absolute",
            left: 0,
            right: 0,
            top: 80,
            textAlign: "center",
            fontSize: 92,
            fontWeight: 800,
            letterSpacing: -2,
            color: colors.primary,
          }}
        >
          What it does
        </div>
        {CARD_BEATS.map((id, i) => {
          const card = beatById(id).card;
          if (!card) throw new Error(`beat ${id} has no card text`);
          const Icon = ICONS[i];
          const local = frame - i * stagger;
          const opacity = interpolate(local, [0, enter], [0, 1], clamp);
          const y = reducedMotion ? 0 : interpolate(local, [0, enter], [24, 0], clamp);
          const isActive = i === active;
          return (
            <div
              key={id}
              style={{
                position: "absolute",
                left: 80,
                right: 80,
                top: 240 + i * 232,
                height: 200,
                boxSizing: "border-box",
                display: "flex",
                alignItems: "center",
                gap: 36,
                padding: "0 40px",
                borderRadius: 24,
                background: colors.surface,
                border: `${isActive ? 3 : 2}px solid ${isActive ? colors.primary : colors.border}`,
                boxShadow: isActive ? "0 10px 26px rgba(7, 94, 117, 0.18)" : "0 4px 14px rgba(15, 27, 36, 0.06)",
                opacity,
                transform: `translateY(${y}px)`,
              }}
            >
              <div style={{ flex: "0 0 96px" }}>
                <Icon size={96} />
              </div>
              <div>
                <div style={{ fontSize: 44, fontWeight: 700, color: colors.textPrimary, lineHeight: 1.15 }}>{card.title}</div>
                <div style={{ fontSize: 30, color: colors.textSecondary, marginTop: 10, lineHeight: 1.3 }}>{card.line}</div>
              </div>
            </div>
          );
        })}
        {CARD_BEATS.map((id) => (
          <VoCaption key={`cap-${id}`} beatId={id} parentStartSec={startSec} />
        ))}
      </SafeSquare>
    </Scene>
  );
};
