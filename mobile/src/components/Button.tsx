import { ActivityIndicator, Pressable, StyleSheet, Text } from "react-native";
import { maxFontScale, minTouch, radius, space, type, useColors } from "@/theme/useTheme";

// Every control is at least 44pt tall (touchTarget.min in design/tokens.json).
export function Button({
  label,
  onPress,
  variant = "primary",
  busy = false,
  disabled = false,
  hint,
}: {
  label: string;
  onPress: () => void;
  variant?: "primary" | "secondary" | "danger";
  busy?: boolean;
  disabled?: boolean;
  hint?: string;
}) {
  const c = useColors();
  const bg = variant === "primary" ? c.primary : variant === "danger" ? c.surface : c.surfaceMuted;
  const fg = variant === "primary" ? c.textOnPrimary : variant === "danger" ? c.danger : c.textPrimary;
  const inactive = disabled || busy;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityHint={hint}
      accessibilityState={{ disabled: inactive, busy }}
      disabled={inactive}
      onPress={onPress}
      style={({ pressed }) => [
        styles.base,
        { backgroundColor: bg, borderColor: variant === "danger" ? c.danger : "transparent", opacity: inactive ? 0.5 : 1 },
        pressed && { backgroundColor: variant === "primary" ? c.primaryPressed : c.border },
      ]}
    >
      {busy ? (
        <ActivityIndicator color={fg} />
      ) : (
        <Text maxFontSizeMultiplier={maxFontScale} style={[styles.label, { color: fg }]}>
          {label}
        </Text>
      )}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  base: {
    minHeight: minTouch,
    paddingHorizontal: space[4],
    borderRadius: radius.md,
    borderWidth: 1,
    alignItems: "center",
    justifyContent: "center",
  },
  label: { fontSize: type.headline.size, lineHeight: type.headline.lineHeight, fontWeight: "600" },
});
