import React from "react";
import { AbsoluteFill, Audio, Sequence, staticFile } from "remotion";
import { FontFaces } from "./components/Scene";
import { beatById, span, toFrame } from "./timing";
import { colors } from "./theme";
import { Logo } from "./scenes/Logo";
import { Hook } from "./scenes/Hook";
import { FlowScene } from "./scenes/Flow";
import { Features } from "./scenes/Features";
import { BuiltWith } from "./scenes/BuiltWith";
import { CTA } from "./scenes/CTA";
import { flows } from "./flows";

// reducedMotion: swaps whip-pans for fades and removes the ripple and press scale (see README).
export type PromoProps = { reducedMotion: boolean };

export const Promo: React.FC<PromoProps> = ({ reducedMotion }) => {
  const featureBeats = ["b4a-card-score", "b4b-card-offline", "b4c-card-window"];
  const featureStart = beatById(featureBeats[0]).start;
  const featureSpan = {
    from: toFrame(featureStart),
    durationInFrames: toFrame(beatById(featureBeats[2]).start + beatById(featureBeats[2]).duration) - toFrame(featureStart),
  };
  return (
    <AbsoluteFill style={{ background: colors.bg }}>
      <FontFaces />

      <Sequence {...span("b1-logo")}>
        <Logo reducedMotion={reducedMotion} />
      </Sequence>

      <Sequence {...span("b2-hook")}>
        <Hook reducedMotion={reducedMotion} />
      </Sequence>

      {flows.map((flow, i) => (
        <Sequence key={flow.beatId} {...span(flow.beatId)}>
          <FlowScene flow={flow} index={i + 1} total={flows.length} reducedMotion={reducedMotion} />
        </Sequence>
      ))}

      <Sequence {...featureSpan}>
        <Features reducedMotion={reducedMotion} startSec={featureStart} />
      </Sequence>

      <Sequence {...span("b5-built-with")}>
        <BuiltWith reducedMotion={reducedMotion} />
      </Sequence>

      <Sequence {...span("b6-cta")}>
        <CTA reducedMotion={reducedMotion} />
      </Sequence>

      {/* One audio file for the whole timeline: effects and (once supplied) music, mixed by tools/mix.py */}
      <Audio src={staticFile("audio/mix.wav")} />
    </AbsoluteFill>
  );
};
