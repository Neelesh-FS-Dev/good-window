import { useState } from "react";
import { FlatList, RefreshControl, StyleSheet, Text, View, Pressable } from "react-native";
import { router, Stack, useLocalSearchParams } from "expo-router";
import type { Activity } from "@/api/types";
import { Attribution } from "@/components/Attribution";
import { Button } from "@/components/Button";
import { HourRow } from "@/components/HourRow";
import { ScoreBadge } from "@/components/ScoreBadge";
import { Skeleton } from "@/components/Skeleton";
import { StatusBanner } from "@/components/StatusBanner";
import { useForecast } from "@/data/useForecast";
import { RATING_LABEL, formatFetchedAt, formatWindowRange } from "@/lib/score";
import { maxFontScale, minTouch, radius, space, type, useColors } from "@/theme/useTheme";

const ACTIVITIES: { id: Activity; label: string }[] = [
  { id: "walk", label: "Walk" },
  { id: "run", label: "Run" },
  { id: "cycle", label: "Cycle" },
  { id: "dining", label: "Outdoor dining" },
];

export default function ForecastScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const c = useColors();
  const [activity, setActivity] = useState<Activity>("walk");
  const { state, reload } = useForecast(id, activity);
  const [refreshing, setRefreshing] = useState(false);

  const header = (
    <View style={styles.header}>
      <View accessibilityRole="tablist" style={styles.tabs}>
        {ACTIVITIES.map((a) => {
          const selected = a.id === activity;
          return (
            <Pressable
              key={a.id}
              accessibilityRole="tab"
              accessibilityState={{ selected }}
              accessibilityLabel={a.label}
              onPress={() => setActivity(a.id)}
              style={[styles.tab, { backgroundColor: selected ? c.primary : c.surfaceMuted }]}
            >
              <Text maxFontSizeMultiplier={maxFontScale} style={{ color: selected ? c.textOnPrimary : c.textPrimary, fontSize: type.footnote.size, fontWeight: "600" }}>
                {a.label}
              </Text>
            </Pressable>
          );
        })}
      </View>

      {state.status === "offline" ? <StatusBanner savedAt={state.savedAt} /> : null}

      {state.forecast ? (
        <View style={[styles.card, { backgroundColor: c.surface, borderColor: c.border }]}>
          <Text accessibilityRole="header" maxFontSizeMultiplier={maxFontScale} style={[styles.h2, { color: c.textPrimary }]}>Best window</Text>
          {state.forecast.best_window ? (
            <View style={{ gap: space[2] }}>
              <Text maxFontSizeMultiplier={maxFontScale} style={{ color: c.textPrimary, fontSize: type.body.size }}>
                {formatWindowRange(state.forecast.best_window.start, state.forecast.best_window.end)}, {state.forecast.best_window.hours} hours
              </Text>
              <ScoreBadge score={Math.round(state.forecast.best_window.mean_score)} rating={state.forecast.best_window.rating} />
            </View>
          ) : null}
          <Text maxFontSizeMultiplier={maxFontScale} style={{ color: c.textSecondary, fontSize: type.subhead.size }}>
            {state.forecast.summary}
          </Text>
          <Text maxFontSizeMultiplier={maxFontScale} style={{ color: c.textTertiary, fontSize: type.caption.size }}>
            Forecast updated {formatFetchedAt(state.forecast.source.forecast_fetched_at)}
            {state.forecast.source.air_quality_fetched_at
              ? `. Air quality updated ${formatFetchedAt(state.forecast.source.air_quality_fetched_at)}`
              : ". Air quality unavailable"}
          </Text>
          <Text maxFontSizeMultiplier={maxFontScale} style={{ color: c.textTertiary, fontSize: type.caption.size }}>
            Scoring v{state.forecast.scoring_version}. Ratings: {Object.values(RATING_LABEL).join(", ")}.
          </Text>
          <Button label={`Alerts for ${state.forecast.location.label}`} variant="secondary" onPress={() => router.push({ pathname: "/alerts", params: { location: id } })} />
        </View>
      ) : null}
    </View>
  );

  if (state.status === "loading") {
    return (
      <View style={[styles.screen, { backgroundColor: c.background }]}>
        {header}
        <View style={{ gap: space[3] }} accessibilityLabel="Loading forecast">
          {Array.from({ length: 6 }).map((_, i) => <Skeleton key={i} height={minTouch} />)}
        </View>
      </View>
    );
  }
  if (state.status === "error") {
    return (
      <View style={[styles.screen, { backgroundColor: c.background }]}>
        {header}
        <Text role="alert" maxFontSizeMultiplier={maxFontScale} style={{ color: c.danger, fontSize: type.body.size }}>{state.message}</Text>
        <Button label="Try again" onPress={reload} />
      </View>
    );
  }

  return (
    <View style={[styles.screen, { backgroundColor: c.background }]}>
      <Stack.Screen options={{ title: state.forecast.location.label }} />
      <FlatList
        data={state.forecast.hours}
        keyExtractor={(h) => h.time}
        ListHeaderComponent={header}
        ListFooterComponent={<Attribution lines={state.forecast.source.attribution} />}
        refreshControl={
          <RefreshControl refreshing={refreshing} onRefresh={async () => { setRefreshing(true); await reload(); setRefreshing(false); }} />
        }
        renderItem={({ item }) => <HourRow hour={item} />}
        contentContainerStyle={{ paddingHorizontal: space[4], paddingBottom: space[8] }}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1 },
  header: { gap: space[3], paddingTop: space[3], paddingBottom: space[2] },
  tabs: { flexDirection: "row", flexWrap: "wrap", gap: space[2] },
  tab: { minHeight: minTouch, minWidth: minTouch, paddingHorizontal: space[3], borderRadius: radius.pill, alignItems: "center", justifyContent: "center" },
  card: { padding: space[4], borderRadius: radius.lg, borderWidth: StyleSheet.hairlineWidth, gap: space[2] },
  h2: { fontSize: type.title2.size, lineHeight: type.title2.lineHeight, fontWeight: "600" },
});
