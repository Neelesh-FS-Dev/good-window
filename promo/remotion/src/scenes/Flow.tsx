import React from "react";
import { Scene, SafeSquare } from "../components/Scene";
import { Phone } from "../components/Phone";
import { CursorOverlay, CursorPath } from "../components/Cursor";
import { VoCaption } from "../components/VoCaption";
import { beatById } from "../timing";
import { colors } from "../theme";
import type { Flow } from "../flows";
import cursorData from "../data/cursor-path.json";
import footage from "../data/footage.json";

const cursorPath = cursorData as CursorPath;
const clips = footage as Record<string, string>;

// One live-app flow (beat 3). The phone shows the real recording when it exists; otherwise a DRAFT slate.
export const FlowScene: React.FC<{ flow: Flow; index: number; total: number; reducedMotion: boolean }> = ({
  flow,
  index,
  total,
  reducedMotion,
}) => {
  const beat = beatById(flow.beatId);
  const clip = clips[flow.flowId] ?? null;

  return (
    <Scene bg={colors.bg} enter="whip" reducedMotion={reducedMotion}>
      <SafeSquare>
        <div
          style={{
            position: "absolute",
            left: 80,
            right: 80,
            top: 52,
            textAlign: "center",
            fontSize: 36,
            fontWeight: 700,
            lineHeight: 1.2,
            color: colors.textPrimary,
          }}
        >
          <span style={{ color: colors.primary, fontWeight: 800 }}>{index}/{total}</span>
          {"  "}
          {flow.title}
        </div>
        <Phone clip={clip} slateTitle={`${index}. ${flow.title.split(":")[0]}`} slateSteps={flow.steps}>
          <CursorOverlay path={cursorPath} flowId={flow.flowId} reducedMotion={reducedMotion} />
        </Phone>
        <VoCaption beatId={beat.id} parentStartSec={beat.start} />
      </SafeSquare>
    </Scene>
  );
};
