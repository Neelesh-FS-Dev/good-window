import { useEffect, useState } from "react";
import { ActivityIndicator, Pressable, StyleSheet, Text, View } from "react-native";
import { Stack } from "expo-router";
import * as Sentry from "@sentry/react-native";
import { ensureSession } from "@/api/client";
import { maxFontScale, space, type, useColors } from "@/theme/useTheme";

// Crash and error reporting is on only when a DSN is set (never in local development).
const SENTRY_DSN = process.env.EXPO_PUBLIC_SENTRY_DSN;
if (SENTRY_DSN) Sentry.init({ dsn: SENTRY_DSN, tracesSampleRate: 0.1, enableAutoSessionTracking: true });

function RootLayout() {
  const c = useColors();
  const [ready, setReady] = useState(false);
  const [failed, setFailed] = useState(false);

  const start = () => {
    setFailed(false);
    ensureSession()
      .then(() => setReady(true))
      .catch((e) => {
        Sentry.captureException(e);
        setFailed(true);
      });
  };
  useEffect(start, []);

  if (failed) {
    return (
      <View style={[styles.center, { backgroundColor: c.background }]}>
        <Text maxFontSizeMultiplier={maxFontScale} style={{ color: c.textPrimary, fontSize: type.body.size, textAlign: "center" }}>
          Could not start. Check your connection and try again.
        </Text>
        <Pressable accessibilityRole="button" onPress={start} style={styles.retry}>
          <Text maxFontSizeMultiplier={maxFontScale} style={{ color: c.primary, fontSize: type.headline.size }}>Try again</Text>
        </Pressable>
      </View>
    );
  }
  if (!ready) {
    return (
      <View style={[styles.center, { backgroundColor: c.background }]}>
        <ActivityIndicator color={c.primary} accessibilityLabel="Starting Good Window" />
      </View>
    );
  }
  return (
    <Stack
      screenOptions={{
        headerStyle: { backgroundColor: c.surface },
        headerTintColor: c.primary,
        headerTitleStyle: { color: c.textPrimary, fontSize: type.headline.size },
        contentStyle: { backgroundColor: c.background },
      }}
    >
      <Stack.Screen name="index" options={{ title: "Places" }} />
      <Stack.Screen name="add-place" options={{ title: "Add a place" }} />
      <Stack.Screen name="place/[id]" options={{ title: "Forecast" }} />
      <Stack.Screen name="activities" options={{ title: "Activities" }} />
      <Stack.Screen name="alerts" options={{ title: "Alerts" }} />
      <Stack.Screen name="quiet-hours" options={{ title: "Quiet hours" }} />
      <Stack.Screen name="settings" options={{ title: "Settings" }} />
    </Stack>
  );
}

export default SENTRY_DSN ? Sentry.wrap(RootLayout) : RootLayout;

const styles = StyleSheet.create({
  center: { flex: 1, alignItems: "center", justifyContent: "center", padding: space[6], gap: space[4] },
  retry: { minHeight: 44, minWidth: 44, alignItems: "center", justifyContent: "center" },
});
