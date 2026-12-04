import { useEffect, useState } from "react";
import { ActivityIndicator, FlatList, Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { router } from "expo-router";
import { ApiError, request } from "@/api/client";
import type { GeocodeResult, Location } from "@/api/types";
import { maxFontScale, minTouch, radius, space, type, useColors } from "@/theme/useTheme";

const MIN_QUERY = 2; // matches the API minimum (openapi geocode q minLength: 2)

export default function AddPlaceScreen() {
  const c = useColors();
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<GeocodeResult[]>([]);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);

  // Debounced search: one request after the user pauses typing.
  useEffect(() => {
    const q = query.trim();
    if (q.length < MIN_QUERY) {
      setResults([]);
      setMessage(null);
      return;
    }
    const t = setTimeout(async () => {
      setBusy(true);
      try {
        const res = await request<{ items: GeocodeResult[] }>("GET", `/v1/geocode?q=${encodeURIComponent(q)}`);
        setResults(res.items);
        setMessage(res.items.length ? null : "No places found. Try another name.");
      } catch (e) {
        setMessage(e instanceof ApiError ? e.message : "Search failed. Check your connection.");
      } finally {
        setBusy(false);
      }
    }, 400);
    return () => clearTimeout(t);
  }, [query]);

  const choose = async (r: GeocodeResult) => {
    setBusy(true);
    try {
      const display = [r.name, r.admin1, r.country].filter(Boolean).join(", ");
      const saved = await request<Location>("POST", "/v1/locations", {
        label: r.name.slice(0, 60),
        latitude: r.latitude,
        longitude: r.longitude,
        display_name: display.slice(0, 200),
      });
      router.replace({ pathname: "/place/[id]", params: { id: saved.id } });
    } catch (e) {
      setMessage(e instanceof ApiError ? e.message : "Could not save this place.");
      setBusy(false);
    }
  };

  return (
    <View style={[styles.screen, { backgroundColor: c.background }]}>
      <Text maxFontSizeMultiplier={maxFontScale} nativeID="search-label" style={[styles.label, { color: c.textPrimary }]}>
        Search by city or area
      </Text>
      <TextInput
        accessibilityLabelledBy="search-label"
        value={query}
        onChangeText={setQuery}
        autoCorrect={false}
        autoCapitalize="words"
        returnKeyType="search"
        placeholder="For example, Pune"
        placeholderTextColor={c.textTertiary}
        style={[styles.input, { color: c.textPrimary, backgroundColor: c.surface, borderColor: c.borderInput }]}
      />
      {busy ? <ActivityIndicator color={c.primary} /> : null}
      {message ? (
        <Text role="alert" maxFontSizeMultiplier={maxFontScale} style={{ color: c.textSecondary, fontSize: type.footnote.size }}>
          {message}
        </Text>
      ) : null}
      <FlatList
        data={results}
        keyExtractor={(r) => `${r.latitude},${r.longitude}`}
        renderItem={({ item }) => (
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={`${item.name}, ${[item.admin1, item.country].filter(Boolean).join(", ")}`}
            disabled={busy}
            onPress={() => choose(item)}
            style={({ pressed }) => [styles.row, { backgroundColor: pressed ? c.surfaceMuted : c.surface, borderColor: c.border }]}
          >
            <Text maxFontSizeMultiplier={maxFontScale} style={{ color: c.textPrimary, fontSize: type.headline.size, fontWeight: "600" }}>{item.name}</Text>
            <Text maxFontSizeMultiplier={maxFontScale} style={{ color: c.textSecondary, fontSize: type.footnote.size }}>
              {[item.admin1, item.country].filter(Boolean).join(", ")}
            </Text>
          </Pressable>
        )}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, padding: space[4], gap: space[3] },
  label: { fontSize: type.subhead.size },
  input: { minHeight: minTouch, borderRadius: radius.md, borderWidth: 1, paddingHorizontal: space[4], fontSize: type.body.size },
  row: { minHeight: minTouch, padding: space[3], borderRadius: radius.md, borderWidth: StyleSheet.hairlineWidth, marginBottom: space[2] },
});
