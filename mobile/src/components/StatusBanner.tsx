import { StyleSheet, Text, View } from "react-native";
import { formatFetchedAt } from "@/lib/score";
import { maxFontScale, radius, space, type, useColors } from "@/theme/useTheme";

// Tells the user when the forecast is cached, and when it was fetched.
export function StatusBanner({ savedAt }: { savedAt: string }) {
  const c = useColors();
  const text = `Offline. Showing the forecast saved at ${formatFetchedAt(savedAt)}.`;
  return (
    <View accessible role="alert" style={[styles.box, { backgroundColor: c.surfaceMuted, borderColor: c.borderInput }]}>
      <Text maxFontSizeMultiplier={maxFontScale} style={{ color: c.textPrimary, fontSize: type.footnote.size, lineHeight: type.footnote.lineHeight }}>
        {text}
      </Text>
    </View>
  );
}

const styles = StyleSheet.create({
  box: { padding: space[3], borderRadius: radius.md, borderWidth: StyleSheet.hairlineWidth },
});
