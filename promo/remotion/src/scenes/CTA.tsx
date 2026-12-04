import React from "react";
import { Img, interpolate, staticFile, useCurrentFrame, useVideoConfig } from "remotion";
import { Scene, SafeSquare } from "../components/Scene";
import { VoCaption } from "../components/VoCaption";
import { beatById } from "../timing";
import { colors } from "../theme";
import config from "../data/config.json";

// Beat 6, 37 to 40 s: end card with a fade. Repo link always; app link only once it exists in promo/config.json.
export const CTA: React.FC<{ reducedMotion: boolean }> = ({ reducedMotion }) => {
  // reducedMotion is passed through to Scene; the end card has no other motion.
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const beat = beatById("b6-cta");
  const cfg = config as { repo_url: string; app_link: string | null };

  // The end card starts on its brand background (no blank frame). The logo and wordmark fade in over 0.4 s.
  const fade = interpolate(frame, [0, Math.round(0.4 * fps)], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });

  return (
    <Scene bg={colors.primary} enter="none" reducedMotion={reducedMotion}>
      <SafeSquare>
        <div style={{ position: "absolute", inset: 0, opacity: fade }}>
          <Img
            src={staticFile("brand/icon.png")}
            style={{
              position: "absolute",
              left: 370,
              top: 170,
              width: 340,
              height: 340,
              borderRadius: 80,
              boxShadow: `0 0 0 8px ${colors.accent}, 0 22px 44px rgba(0, 0, 0, 0.25)`,
            }}
          />
          <div
            style={{
              position: "absolute",
              left: 0,
              right: 0,
              top: 560,
              textAlign: "center",
              fontSize: 84,
              fontWeight: 800,
              letterSpacing: -2,
              color: colors.textOnPrimary,
            }}
          >
            Good Window
          </div>
          <div
            style={{
              position: "absolute",
              left: 40,
              right: 40,
              top: 690,
              textAlign: "center",
              fontSize: 36,
              fontWeight: 600,
              color: colors.accent,
            }}
          >
            {cfg.repo_url.replace("https://", "")}
          </div>
          {cfg.app_link ? (
            <div
              style={{
                position: "absolute",
                left: 40,
                right: 40,
                top: 750,
                textAlign: "center",
                fontSize: 36,
                fontWeight: 600,
                color: colors.accent,
              }}
            >
              {cfg.app_link.replace("https://", "")}
            </div>
          ) : null}
        </div>
        <VoCaption beatId={beat.id} parentStartSec={beat.start} />
      </SafeSquare>
    </Scene>
  );
};
