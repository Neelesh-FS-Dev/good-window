// Beat timing comes from promo/timeline.json (copied to src/data by tools/sync_assets.sh).
// In the captions-only version the timeline is built by tools/build_timeline.py from the beat durations
// in script/beats.json (storyboard timings on the 30 fps grid).
import timelineData from "./data/timeline.json";

export type Beat = {
  id: string;
  name: string;
  start: number;
  duration: number;
  vo_seconds: number;
  vo_offset?: number;
  vo: string | null;
  card?: { title: string; line: string }; // feature cards (beat 4)
};

export const FPS = 30;
export const beats: Beat[] = (timelineData as { beats: Beat[] }).beats;

export const beatById = (id: string): Beat => {
  const beat = beats.find((b) => b.id === id);
  if (!beat) throw new Error(`timeline has no beat "${id}"`);
  return beat;
};

export const toFrame = (seconds: number) => Math.round(seconds * FPS);

// Start and length of a beat in frames, for <Sequence>.
export const span = (id: string) => {
  const b = beatById(id);
  return { from: toFrame(b.start), durationInFrames: toFrame(b.duration) };
};

// Start and length covering several consecutive beats.
export const spanOf = (ids: string[]) => {
  const first = beatById(ids[0]);
  const last = beatById(ids[ids.length - 1]);
  const from = toFrame(first.start);
  return { from, durationInFrames: toFrame(last.start + last.duration) - from };
};

export const totalFrames = () => toFrame((timelineData as { total_seconds: number }).total_seconds);
