import { useEffect, useState } from "react";
import { AccessibilityInfo, useColorScheme } from "react-native";
import { tokens } from "./tokens.generated";

// Colours for the current system appearance (light or dark).
export function useColors() {
  const scheme = useColorScheme() === "dark" ? "dark" : "light";
  return tokens.themes[scheme];
}

// Respects the system "Reduce Motion" setting. Animations must check this before running.
export function useReduceMotion(): boolean {
  const [reduce, setReduce] = useState(false);
  useEffect(() => {
    let active = true;
    AccessibilityInfo.isReduceMotionEnabled().then((v) => active && setReduce(v));
    const sub = AccessibilityInfo.addEventListener("reduceMotionChanged", setReduce);
    return () => {
      active = false;
      sub.remove();
    };
  }, []);
  return reduce;
}

export const space = tokens.spacing;
export const radius = tokens.radius;
export const type = tokens.typography.scale;
export const maxFontScale = tokens.typography.maxFontSizeMultiplier;
export const minTouch = tokens.touchTarget.min;
export const motion = tokens.motion;
