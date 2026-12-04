import { useEffect } from "react";
import Animated, { cancelAnimation, useAnimatedStyle, useSharedValue, withRepeat, withTiming } from "react-native-reanimated";
import { motion, radius, useColors, useReduceMotion } from "@/theme/useTheme";

// Placeholder while data loads. Pulses unless the system asks for reduced motion.
export function Skeleton({ height = 16, width = "100%" }: { height?: number; width?: number | `${number}%` }) {
  const c = useColors();
  const reduce = useReduceMotion();
  const opacity = useSharedValue(1);

  useEffect(() => {
    if (reduce) return;
    opacity.value = withRepeat(withTiming(0.5, { duration: motion.durationSlow }), -1, true);
    return () => cancelAnimation(opacity);
  }, [reduce, opacity]);

  const style = useAnimatedStyle(() => ({ opacity: opacity.value }));
  return (
    <Animated.View
      accessibilityElementsHidden
      importantForAccessibility="no"
      style={[{ height, width, borderRadius: radius.sm, backgroundColor: c.skeleton }, style]}
    />
  );
}
