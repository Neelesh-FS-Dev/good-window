import React from "react";
import { Composition } from "remotion";
import { FPS, totalFrames } from "./timing";
import { Promo } from "./Promo";
import { Thumbnail } from "./Thumbnail";

// Two crops from one design. Key content sits in the central 1080 x 1080 square of both.
export const RemotionRoot: React.FC = () => (
  <>
    <Composition
      id="Promo-4x5"
      component={Promo}
      durationInFrames={totalFrames()}
      fps={FPS}
      width={1080}
      height={1350}
      defaultProps={{ reducedMotion: false }}
    />
    <Composition
      id="Promo-16x9"
      component={Promo}
      durationInFrames={totalFrames()}
      fps={FPS}
      width={1920}
      height={1080}
      defaultProps={{ reducedMotion: false }}
    />
    <Composition id="Thumbnail" component={Thumbnail} durationInFrames={1} fps={FPS} width={1280} height={720} />
  </>
);
