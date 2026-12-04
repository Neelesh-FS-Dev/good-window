import React from "react";
import { Sequence } from "remotion";
import { Caption } from "./Caption";
import { beatById, toFrame } from "../timing";

// Shows a beat's caption line (the narration text) for the whole beat.
// parentStartSec is the start (seconds) of the Sequence this caption sits in, so the local frame is correct.
// Text comes from the beat's `vo` field: the same line that goes into captions.srt and captions.vtt.
export const VoCaption: React.FC<{ beatId: string; parentStartSec: number; tone?: "light" | "dark" }> = ({
  beatId,
  parentStartSec,
  tone,
}) => {
  const beat = beatById(beatId);
  if (!beat.vo) return null;
  const offset = beat.vo_offset ?? 0;
  const from = toFrame(beat.start + offset - parentStartSec);
  const durationInFrames = toFrame(beat.vo_seconds);
  return (
    <Sequence from={from} durationInFrames={durationInFrames} layout="none">
      <Caption text={beat.vo} tone={tone} />
    </Sequence>
  );
};
