import { useEffect, useState } from "react";
import { ScrollView, StyleSheet, Switch, Text, View, Pressable } from "react-native";
import { ApiError, request } from "@/api/client";
import type { ActivitySetting, Activity, Tolerance } from "@/api/types";
import { Button } from "@/components/Button";
import { maxFontScale, minTouch, radius, space, type, useColors } from "@/theme/useTheme";

const NAMES: Record<Activity, string> = { walk: "Walk", run: "Run", cycle: "Cycle", dining: "Outdoor dining" };
const TOLERANCE: { id: Tolerance; label: string; hint: string }[] = [
  { id: "strict", label: "Strict", hint: "Only the calmest hours count" },
  { id: "standard", label: "Standard", hint: "The default" },
  { id: "relaxed", label: "Relaxed", hint: "Accepts more wind and rain" },
];

export default function ActivitiesScreen() {
  const c = useColors();
  const [items, setItems] = useState<ActivitySetting[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);

  useEffect(() => {
    request<{ items: ActivitySetting[] }>("GET", "/v1/activities")
      .then((r) => setItems(r.items))
      .catch((e) => setMessage(e instanceof ApiError ? e.message : "Could not load activities."));
  }, []);

  const update = (activity: Activity, patch: Partial<ActivitySetting>) =>
    setItems((prev) => prev?.map((i) => (i.activity === activity ? { ...i, ...patch } : i)) ?? null);

  const save = async () => {
    if (!items) return;
    setBusy(true);
    setMessage(null);
    try {
      await request("PUT", "/v1/activities", { items });
      setMessage("Saved.");
    } catch (e) {
      setMessage(e instanceof ApiError ? e.message : "Could not save. Try again.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <ScrollView style={{ backgroundColor: c.background }} contentContainerStyle={styles.wrap}>
      <Text maxFontSizeMultiplier={maxFontScale} style={{ color: c.textSecondary, fontSize: type.subhead.size }}>
        Choose which activities you want scored, and how strict the scoring is.
      </Text>
      {items?.map((s) => (
        <View key={s.activity} style={[styles.card, { backgroundColor: c.surface, borderColor: c.border }]}>
          <View style={styles.rowBetween}>
            <Text accessibilityRole="header" maxFontSizeMultiplier={maxFontScale} style={{ color: c.textPrimary, fontSize: type.headline.size, fontWeight: "600" }}>
              {NAMES[s.activity]}
            </Text>
            <Switch
              accessibilityLabel={`Score ${NAMES[s.activity]}`}
              value={s.enabled}
              onValueChange={(v) => update(s.activity, { enabled: v })}
              trackColor={{ true: c.primary, false: c.border }}
            />
          </View>
          <View accessibilityRole="tablist" accessibilityLabel={`${NAMES[s.activity]} tolerance`} style={styles.tabs}>
            {TOLERANCE.map((t) => {
              const selected = s.tolerance === t.id;
              return (
                <Pressable
                  key={t.id}
                  accessibilityRole="tab"
                  accessibilityLabel={`${t.label}. ${t.hint}`}
                  accessibilityState={{ selected, disabled: !s.enabled }}
                  disabled={!s.enabled}
                  onPress={() => update(s.activity, { tolerance: t.id })}
                  style={[styles.tab, { backgroundColor: selected ? c.primary : c.surfaceMuted, opacity: s.enabled ? 1 : 0.5 }]}
                >
                  <Text maxFontSizeMultiplier={maxFontScale} style={{ color: selected ? c.textOnPrimary : c.textPrimary, fontSize: type.footnote.size, fontWeight: "600" }}>
                    {t.label}
                  </Text>
                </Pressable>
              );
            })}
          </View>
        </View>
      ))}
      {message ? (
        <Text role={message === "Saved." ? "status" : "alert"} maxFontSizeMultiplier={maxFontScale} style={{ color: c.textSecondary, fontSize: type.footnote.size }}>
          {message}
        </Text>
      ) : null}
      <Button label="Save activities" onPress={save} busy={busy} disabled={!items} />
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  wrap: { padding: space[4], gap: space[3] },
  card: { padding: space[4], borderRadius: radius.lg, borderWidth: StyleSheet.hairlineWidth, gap: space[3] },
  rowBetween: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", minHeight: minTouch },
  tabs: { flexDirection: "row", flexWrap: "wrap", gap: space[2] },
  tab: { minHeight: minTouch, paddingHorizontal: space[3], borderRadius: radius.pill, alignItems: "center", justifyContent: "center" },
});
