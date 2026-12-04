import { StyleSheet, Text, View } from "react-native";
import { maxFontScale, space, type, useColors } from "@/theme/useTheme";

// Data attribution is required by the providers' terms. It is shown on every forecast and in Settings.
export function Attribution({ lines }: { lines: string[] }) {
  const c = useColors();
  return (
    <View style={styles.wrap}>
      {lines.map((line) => (
        <Text key={line} maxFontSizeMultiplier={maxFontScale} style={{ color: c.textTertiary, fontSize: type.caption.size, lineHeight: type.caption.lineHeight }}>
          {line}
        </Text>
      ))}
    </View>
  );
}

const styles = StyleSheet.create({ wrap: { gap: space[1], paddingVertical: space[2] } });
