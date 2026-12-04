import { useCallback, useEffect, useState } from "react";
import { FlatList, Pressable, RefreshControl, StyleSheet, Text, View } from "react-native";
import { router } from "expo-router";
import { ApiError, request } from "@/api/client";
import type { Location } from "@/api/types";
import { Button } from "@/components/Button";
import { maxFontScale, space, type, useColors } from "@/theme/useTheme";

export default function PlacesScreen() {
  const c = useColors();
  const [places, setPlaces] = useState<Location[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [refreshing, setRefreshing] = useState(false);

  const load = useCallback(async () => {
    try {
      const res = await request<{ items: Location[] }>("GET", "/v1/locations");
      setPlaces(res.items);
      setError(null);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Could not load your places.");
    } finally {
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  return (
    <View style={[styles.screen, { backgroundColor: c.background }]}>
      <View style={styles.actions}>
        <Button label="Add a place" onPress={() => router.push("/add-place")} />
        <Button label="Settings" variant="secondary" onPress={() => router.push("/settings")} />
      </View>
      {error ? (
        <View style={styles.message}>
          <Text role="alert" maxFontSizeMultiplier={maxFontScale} style={{ color: c.danger, fontSize: type.body.size }}>{error}</Text>
          <Button label="Try again" variant="secondary" onPress={load} />
        </View>
      ) : null}
      <FlatList
        data={places ?? []}
        keyExtractor={(p) => p.id}
        refreshControl={<RefreshControl refreshing={refreshing} onRefresh={() => { setRefreshing(true); load(); }} />}
        ListEmptyComponent={
          places ? (
            <Text maxFontSizeMultiplier={maxFontScale} style={[styles.empty, { color: c.textSecondary }]}>
              No places yet. Add a place to see its 48-hour forecast.
            </Text>
          ) : null
        }
        renderItem={({ item }) => (
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={`${item.label}, ${item.display_name}`}
            accessibilityHint="Opens the 48-hour forecast"
            onPress={() => router.push({ pathname: "/place/[id]", params: { id: item.id } })}
            style={({ pressed }) => [styles.row, { backgroundColor: pressed ? c.surfaceMuted : c.surface, borderColor: c.border }]}
          >
            <Text maxFontSizeMultiplier={maxFontScale} style={[styles.label, { color: c.textPrimary }]}>{item.label}</Text>
            <Text maxFontSizeMultiplier={maxFontScale} style={{ color: c.textSecondary, fontSize: type.footnote.size }}>{item.display_name}</Text>
          </Pressable>
        )}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, padding: space[4], gap: space[3] },
  actions: { flexDirection: "row", gap: space[3] },
  message: { gap: space[2] },
  empty: { textAlign: "center", padding: space[6], fontSize: type.body.size },
  row: { minHeight: 44, padding: space[4], borderRadius: 12, borderWidth: StyleSheet.hairlineWidth, marginBottom: space[2], gap: space[1] },
  label: { fontSize: type.headline.size, fontWeight: "600" },
});
