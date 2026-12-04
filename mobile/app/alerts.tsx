import { useCallback, useEffect, useState } from "react";
import { ScrollView, StyleSheet, Switch, Text, View } from "react-native";
import { useLocalSearchParams } from "expo-router";
import { ApiError, request } from "@/api/client";
import type { Activity, AlertSubscription, Location } from "@/api/types";
import { Button } from "@/components/Button";
import { maxFontScale, radius, space, type, useColors } from "@/theme/useTheme";

const NAMES: Record<Activity, string> = { walk: "walking", run: "running", cycle: "cycling", dining: "outdoor dining" };
const ACTIVITIES: Activity[] = ["walk", "run", "cycle", "dining"];

export default function AlertsScreen() {
  const { location: locationParam } = useLocalSearchParams<{ location?: string }>();
  const c = useColors();
  const [alerts, setAlerts] = useState<AlertSubscription[]>([]);
  const [places, setPlaces] = useState<Location[]>([]);
  const [message, setMessage] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const [a, p] = await Promise.all([
        request<{ items: AlertSubscription[] }>("GET", "/v1/alerts"),
        request<{ items: Location[] }>("GET", "/v1/locations"),
      ]);
      setAlerts(a.items);
      setPlaces(p.items);
    } catch (e) {
      setMessage(e instanceof ApiError ? e.message : "Could not load alerts.");
    }
  }, []);
  useEffect(() => {
    load();
  }, [load]);

  const placeName = (id: string) => places.find((p) => p.id === id)?.label ?? "Unknown place";

  const create = async (activity: Activity) => {
    try {
      await request("POST", "/v1/alerts", { location_id: locationParam, activity });
      setMessage(`Alert created for ${NAMES[activity]}.`);
      load();
    } catch (e) {
      setMessage(e instanceof ApiError && e.status === 409 ? "You already have this alert." : "Could not create the alert.");
    }
  };

  const toggle = async (a: AlertSubscription, enabled: boolean) => {
    setAlerts((prev) => prev.map((x) => (x.id === a.id ? { ...x, enabled } : x)));
    try {
      await request("PATCH", `/v1/alerts/${a.id}`, { enabled });
    } catch {
      setMessage("Could not update the alert.");
      load();
    }
  };

  const remove = async (a: AlertSubscription) => {
    try {
      await request("DELETE", `/v1/alerts/${a.id}`);
      setAlerts((prev) => prev.filter((x) => x.id !== a.id));
    } catch {
      setMessage("Could not remove the alert.");
    }
  };

  return (
    <ScrollView style={{ backgroundColor: c.background }} contentContainerStyle={styles.wrap}>
      <Text maxFontSizeMultiplier={maxFontScale} style={{ color: c.textSecondary, fontSize: type.subhead.size }}>
        You get one notification when a good window of at least 2 hours (score 60 or more) is coming up. At most 4 notifications a day.
      </Text>

      {locationParam ? (
        <View style={[styles.card, { backgroundColor: c.surface, borderColor: c.border }]}>
          <Text accessibilityRole="header" maxFontSizeMultiplier={maxFontScale} style={{ color: c.textPrimary, fontSize: type.headline.size, fontWeight: "600" }}>
            New alert for {placeName(locationParam)}
          </Text>
          {ACTIVITIES.map((a) => (
            <Button key={a} label={`Alert me for ${NAMES[a]}`} variant="secondary" onPress={() => create(a)} />
          ))}
        </View>
      ) : null}

      {alerts.map((a) => (
        <View key={a.id} style={[styles.card, { backgroundColor: c.surface, borderColor: c.border }]}>
          <View style={styles.rowBetween}>
            <Text maxFontSizeMultiplier={maxFontScale} style={{ color: c.textPrimary, fontSize: type.headline.size, fontWeight: "600", flexShrink: 1 }}>
              {placeName(a.location_id)}, {NAMES[a.activity]}
            </Text>
            <Switch
              accessibilityLabel={`Alert for ${placeName(a.location_id)}, ${NAMES[a.activity]}`}
              value={a.enabled}
              onValueChange={(v) => toggle(a, v)}
              trackColor={{ true: c.primary, false: c.border }}
            />
          </View>
          <Button label="Remove alert" variant="danger" onPress={() => remove(a)} hint={`Removes the ${NAMES[a.activity]} alert`} />
        </View>
      ))}

      {alerts.length === 0 && !locationParam ? (
        <Text maxFontSizeMultiplier={maxFontScale} style={{ color: c.textSecondary, fontSize: type.body.size }}>
          No alerts yet. Open a place and choose Alerts for it.
        </Text>
      ) : null}

      {message ? (
        <Text role="status" maxFontSizeMultiplier={maxFontScale} style={{ color: c.textSecondary, fontSize: type.footnote.size }}>{message}</Text>
      ) : null}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  wrap: { padding: space[4], gap: space[3] },
  card: { padding: space[4], borderRadius: radius.lg, borderWidth: StyleSheet.hairlineWidth, gap: space[3] },
  rowBetween: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", gap: space[3] },
});
