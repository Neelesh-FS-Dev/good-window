import { useEffect, useState } from "react";
import { ScrollView, StyleSheet, Switch, Text, TextInput, View } from "react-native";
import { ApiError, request } from "@/api/client";
import type { Preferences } from "@/api/types";
import { Button } from "@/components/Button";
import { isValidClock } from "@/lib/time";
import { maxFontScale, minTouch, radius, space, type, useColors } from "@/theme/useTheme";

export default function QuietHoursScreen() {
  const c = useColors();
  const [prefs, setPrefs] = useState<Preferences | null>(null);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);

  useEffect(() => {
    request<Preferences>("GET", "/v1/preferences")
      .then(setPrefs)
      .catch((e) => setMessage(e instanceof ApiError ? e.message : "Could not load settings."));
  }, []);

  const save = async () => {
    if (!prefs) return;
    if (!isValidClock(prefs.quiet_hours.start) || !isValidClock(prefs.quiet_hours.end)) {
      setMessage("Use 24-hour times like 22:30 and 07:00.");
      return;
    }
    setBusy(true);
    try {
      setPrefs(await request<Preferences>("PUT", "/v1/preferences", prefs));
      setMessage("Saved.");
    } catch (e) {
      setMessage(e instanceof ApiError ? e.message : "Could not save. Try again.");
    } finally {
      setBusy(false);
    }
  };

  if (!prefs) {
    return (
      <View style={[styles.wrap, { backgroundColor: c.background }]}>
        <Text role="alert" maxFontSizeMultiplier={maxFontScale} style={{ color: c.textSecondary, fontSize: type.body.size }}>
          {message ?? "Loading…"}
        </Text>
      </View>
    );
  }

  const q = prefs.quiet_hours;
  const field = (label: string, value: string, onChange: (v: string) => void) => (
    <View style={styles.field}>
      <Text nativeID={`${label}-label`} maxFontSizeMultiplier={maxFontScale} style={{ color: c.textPrimary, fontSize: type.body.size }}>{label}</Text>
      <TextInput
        accessibilityLabelledBy={`${label}-label`}
        value={value}
        onChangeText={onChange}
        keyboardType="numbers-and-punctuation"
        maxLength={5}
        editable={q.enabled}
        style={[styles.input, { color: c.textPrimary, borderColor: c.borderInput, backgroundColor: c.surface, opacity: q.enabled ? 1 : 0.5 }]}
      />
    </View>
  );

  return (
    <ScrollView style={{ backgroundColor: c.background }} contentContainerStyle={styles.wrap}>
      <View style={[styles.card, { backgroundColor: c.surface, borderColor: c.border }]}>
        <View style={styles.row}>
          <Text maxFontSizeMultiplier={maxFontScale} style={{ color: c.textPrimary, fontSize: type.headline.size, fontWeight: "600" }}>Quiet hours</Text>
          <Switch
            accessibilityLabel="Quiet hours on"
            value={q.enabled}
            onValueChange={(v) => setPrefs({ ...prefs, quiet_hours: { ...q, enabled: v } })}
            trackColor={{ true: c.primary, false: c.border }}
          />
        </View>
        <Text maxFontSizeMultiplier={maxFontScale} style={{ color: c.textSecondary, fontSize: type.footnote.size }}>
          No alerts are sent between these times, in {prefs.timezone}.
        </Text>
        {field("From", q.start, (v) => setPrefs({ ...prefs, quiet_hours: { ...q, start: v } }))}
        {field("Until", q.end, (v) => setPrefs({ ...prefs, quiet_hours: { ...q, end: v } }))}
      </View>
      {message ? (
        <Text role={message === "Saved." ? "status" : "alert"} maxFontSizeMultiplier={maxFontScale} style={{ color: c.textSecondary, fontSize: type.footnote.size }}>
          {message}
        </Text>
      ) : null}
      <Button label="Save quiet hours" onPress={save} busy={busy} />
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  wrap: { padding: space[4], gap: space[3] },
  card: { padding: space[4], borderRadius: radius.lg, borderWidth: StyleSheet.hairlineWidth, gap: space[3] },
  row: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", minHeight: minTouch },
  field: { gap: space[1] },
  input: { minHeight: minTouch, borderRadius: radius.md, borderWidth: 1, paddingHorizontal: space[3], fontSize: type.body.size, fontVariant: ["tabular-nums"] },
});
