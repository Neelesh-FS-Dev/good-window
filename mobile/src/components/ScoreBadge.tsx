import { StyleSheet, Text, View } from "react-native";
import type { Rating } from "@/api/types";
import { describeScore, RATING_LABEL } from "@/lib/score";
import { radius, space, type, maxFontScale, useColors } from "@/theme/useTheme";

// Colour plus a text label, so the rating is not conveyed by colour alone.
export function ScoreBadge({ score, rating }: { score: number | null; rating: Rating | null }) {
  const c = useColors();
  const pair = rating ? c[`score${capital(rating)}`] : { fg: c.textSecondary, bg: c.surfaceMuted };
  return (
    <View
      accessible
      accessibilityRole="text"
      accessibilityLabel={describeScore(score, rating)}
      style={[styles.badge, { backgroundColor: pair.bg }]}
    >
      <Text maxFontSizeMultiplier={maxFontScale} style={[styles.text, { color: pair.fg }]}>
        {score === null ? "No data" : `${RATING_LABEL[rating!]} ${score}`}
      </Text>
    </View>
  );
}

const capital = (r: Rating) => (r[0].toUpperCase() + r.slice(1)) as "Great" | "Good" | "Fair" | "Poor" | "Avoid";

const styles = StyleSheet.create({
  badge: { paddingHorizontal: space[3], paddingVertical: space[1], borderRadius: radius.pill, alignSelf: "flex-start" },
  text: { fontSize: type.caption.size, lineHeight: type.caption.lineHeight, fontWeight: "600" },
});
