import { useEffect, useState } from "react";
import { Alert, Linking, Platform, ScrollView, StyleSheet, Share, Text, View } from "react-native";
import { router } from "expo-router";
import * as Notifications from "expo-notifications";
import { ApiError, clearSession, ensureSession, request } from "@/api/client";
import type { Source } from "@/api/types";
import { Attribution } from "@/components/Attribution";
import { Button } from "@/components/Button";
import { maxFontScale, radius, space, type, useColors } from "@/theme/useTheme";

export default function SettingsScreen() {
  const c = useColors();
  const [sources, setSources] = useState<Source[]>([]);
  const [message, setMessage] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    request<{ items: Source[] }>("GET", "/v1/sources")
      .then((r) => setSources(r.items))
      .catch(() => setMessage("Could not load data sources."));
  }, []);

  // Registers the native device token (APNs or FCM) so the server can send alerts.
  const enableAlerts = async () => {
    setBusy(true);
    try {
      const perm = await Notifications.requestPermissionsAsync();
      if (!perm.granted) {
        setMessage("Notifications are off. Turn them on in system settings to get alerts.");
        return;
      }
      const token = await Notifications.getDevicePushTokenAsync();
      await request("POST", "/v1/devices", {
        platform: Platform.OS === "ios" ? "ios" : "android",
        push_token: String(token.data),
      });
      setMessage("Alerts are on for this device.");
    } catch (e) {
      setMessage(e instanceof ApiError ? e.message : "Could not turn on alerts.");
    } finally {
      setBusy(false);
    }
  };

  const exportData = async () => {
    setBusy(true);
    try {
      const data = await request<unknown>("GET", "/v1/me/export");
      await Share.share({ message: JSON.stringify(data, null, 2), title: "Good Window data export" });
    } catch (e) {
      setMessage(e instanceof ApiError ? e.message : "Could not export your data.");
    } finally {
      setBusy(false);
    }
  };

  const deleteAccount = () =>
    Alert.alert(
      "Delete your account?",
      "This removes your places, alerts and devices. It cannot be undone.",
      [
        { text: "Cancel", style: "cancel" },
        {
          text: "Delete",
          style: "destructive",
          onPress: async () => {
            try {
              await request("DELETE", "/v1/me");
              await clearSession();
              await ensureSession();
              router.replace("/");
            } catch (e) {
              setMessage(e instanceof ApiError ? e.message : "Could not delete the account.");
            }
          },
        },
      ],
    );

  const sourceLines = sources.map((s) => s.attribution);

  return (
    <ScrollView style={{ backgroundColor: c.background }} contentContainerStyle={styles.wrap}>
      <View style={[styles.card, { backgroundColor: c.surface, borderColor: c.border }]}>
        <Text accessibilityRole="header" maxFontSizeMultiplier={maxFontScale} style={[styles.h2, { color: c.textPrimary }]}>Alerts and schedule</Text>
        <Button label="Turn on alerts on this device" onPress={enableAlerts} busy={busy} />
        <Button label="Activities" variant="secondary" onPress={() => router.push("/activities")} />
        <Button label="Alerts" variant="secondary" onPress={() => router.push("/alerts")} />
        <Button label="Quiet hours" variant="secondary" onPress={() => router.push("/quiet-hours")} />
      </View>

      <View style={[styles.card, { backgroundColor: c.surface, borderColor: c.border }]}>
        <Text accessibilityRole="header" maxFontSizeMultiplier={maxFontScale} style={[styles.h2, { color: c.textPrimary }]}>Data sources</Text>
        <Attribution lines={sourceLines} />
        {sources.map((s) => (
          <Button key={s.id} label={`Licence: ${s.name}`} variant="secondary" onPress={() => Linking.openURL(s.license_url)} hint="Opens the licence in the browser" />
        ))}
      </View>

      <View style={[styles.card, { backgroundColor: c.surface, borderColor: c.border }]}>
        <Text accessibilityRole="header" maxFontSizeMultiplier={maxFontScale} style={[styles.h2, { color: c.textPrimary }]}>Your data</Text>
        <Button label="Export my data" variant="secondary" onPress={exportData} busy={busy} />
        <Button label="Delete my account" variant="danger" onPress={deleteAccount} />
      </View>

      {message ? (
        <Text role="status" maxFontSizeMultiplier={maxFontScale} style={{ color: c.textSecondary, fontSize: type.footnote.size }}>{message}</Text>
      ) : null}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  wrap: { padding: space[4], gap: space[3] },
  card: { padding: space[4], borderRadius: radius.lg, borderWidth: StyleSheet.hairlineWidth, gap: space[3] },
  h2: { fontSize: type.title2.size, lineHeight: type.title2.lineHeight, fontWeight: "600" },
});
