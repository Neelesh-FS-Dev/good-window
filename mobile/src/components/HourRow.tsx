import { StyleSheet, Text, View } from "react-native";
import type { HourScore } from "@/api/types";
import { formatHour, hourLabel } from "@/lib/score";
import { maxFontScale, space, type, useColors } from "@/theme/useTheme";
import { ScoreBadge } from "./ScoreBadge";

// One hour of the 48-hour timeline. Read as a single item by screen readers.
export function HourRow({ hour }: { hour: HourScore }) {
  const c = useColors();
  return (
    <View accessible accessibilityLabel={hourLabel(hour)} style={[styles.row, { borderBottomColor: c.border }]}>
      <Text maxFontSizeMultiplier={maxFontScale} style={[styles.time, { color: c.textPrimary }]}>
        {formatHour(hour.time)}
      </Text>
      <ScoreBadge score={hour.score} rating={hour.rating} />
      {hour.partial ? (
        <Text maxFontSizeMultiplier={maxFontScale} style={{ color: c.textTertiary, fontSize: type.caption.size }}>
          Air quality unavailable
        </Text>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: "row", alignItems: "center", gap: space[3], paddingVertical: space[2], borderBottomWidth: StyleSheet.hairlineWidth, flexWrap: "wrap" },
  time: { width: 64, fontSize: type.callout.size, lineHeight: type.callout.lineHeight, fontVariant: ["tabular-nums"] },
});
