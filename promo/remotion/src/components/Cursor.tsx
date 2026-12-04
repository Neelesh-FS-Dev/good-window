import React from "react";
import { Easing, interpolate, useCurrentFrame, useVideoConfig } from "remotion";
import { colors, viewport } from "../theme";
import { PHONE_HEIGHT } from "./Phone";

// Cursor overlay driven by promo/cursor-path.json (copied to src/data by sync_assets.sh).
// Format written by the recorder:
// {
//   "recorded": true,
//   "viewport": { "width": 390, "height": 844 },
//   "flows": [
//     { "id": "flow-1-add-place", "events": [
//        { "t": 0.00, "type": "move",  "x": 195, "y": 420 },            // seconds from the flow start
//        { "t": 1.10, "type": "click", "x": 210, "y": 300,
//          "target": { "x": 40, "y": 280, "w": 310, "h": 44 } }         // element box, for the press effect
//     ] }
//   ]
// }
export type CursorEvent = {
  t: number;
  type: "move" | "click";
  x: number;
  y: number;
  target?: { x: number; y: number; w: number; h: number };
};
export type CursorFlow = { id: string; events: CursorEvent[] };
export type CursorPath = { recorded: boolean; viewport: { width: number; height: number }; flows: CursorFlow[] };

const RIPPLE_SECONDS = 0.5;
const PRESS_SECONDS = 0.2;

// Position on the viewport at time t: ease-in-out between recorded samples. Null before the first sample.
const positionAt = (events: CursorEvent[], t: number) => {
  const sorted = [...events].sort((a, b) => a.t - b.t);
  let prev: CursorEvent | undefined;
  let next: CursorEvent | undefined;
  for (const ev of sorted) {
    if (ev.t <= t) prev = ev;
    else {
      next = ev;
      break;
    }
  }
  if (!prev) return null;
  if (!next || next.t === prev.t) return { x: prev.x, y: prev.y };
  const p = Easing.inOut(Easing.cubic)(Math.min(1, Math.max(0, (t - prev.t) / (next.t - prev.t))));
  return { x: prev.x + (next.x - prev.x) * p, y: prev.y + (next.y - prev.y) * p };
};

export const CursorOverlay: React.FC<{ path: CursorPath; flowId: string; reducedMotion: boolean }> = ({
  path,
  flowId,
  reducedMotion,
}) => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const flow = path.flows.find((f) => f.id === flowId);
  if (!path.recorded || !flow) return null;

  const t = frame / fps;
  const pos = positionAt(flow.events, t);
  // Recorded viewport (390 x 844) mapped onto the phone screen.
  const scale = PHONE_HEIGHT / viewport.height;
  const clicks = flow.events.filter((e) => e.type === "click");

  return (
    <>
      {clicks.map((c, i) => {
        const age = t - c.t;
        if (age < 0 || age > RIPPLE_SECONDS) return null;
        const p = age / RIPPLE_SECONDS;
        const radius = reducedMotion ? 22 : interpolate(p, [0, 1], [6, 36]);
        const opacity = interpolate(p, [0, 1], [0.55, 0]);
        return (
          <div
            key={`ripple-${i}`}
            style={{
              position: "absolute",
              left: c.x * scale - radius,
              top: c.y * scale - radius,
              width: radius * 2,
              height: radius * 2,
              borderRadius: "50%",
              border: `3px solid ${colors.primary}`,
              background: `${colors.primary}22`,
              opacity,
              pointerEvents: "none",
            }}
          />
        );
      })}
      {!reducedMotion
        ? clicks.map((c, i) => {
            if (!c.target) return null;
            const age = t - c.t;
            if (age < 0 || age > PRESS_SECONDS) return null;
            // Slight scale-down of the tapped element, shown as a press overlay on its box.
            const s = interpolate(age, [0, PRESS_SECONDS / 2, PRESS_SECONDS], [1, 0.96, 1]);
            const { x, y, w, h } = c.target;
            return (
              <div
                key={`press-${i}`}
                style={{
                  position: "absolute",
                  left: x * scale,
                  top: y * scale,
                  width: w * scale,
                  height: h * scale,
                  borderRadius: 12,
                  background: `${colors.primary}1A`,
                  transform: `scale(${s})`,
                  pointerEvents: "none",
                }}
              />
            );
          })
        : null}
      {pos ? (
        <svg
          width={28}
          height={28}
          viewBox="0 0 24 24"
          style={{
            position: "absolute",
            left: pos.x * scale - 3,
            top: pos.y * scale - 2,
            filter: "drop-shadow(0 2px 2px rgba(0,0,0,0.35))",
            pointerEvents: "none",
          }}
          aria-hidden
        >
          <path d="M4 2 L4 19 L8.5 14.8 L11.4 21.5 L14 20.3 L11.2 13.9 L17.5 13.9 Z" fill="#FFFFFF" stroke="#0E1419" strokeWidth={1.4} strokeLinejoin="round" />
        </svg>
      ) : null}
    </>
  );
};
