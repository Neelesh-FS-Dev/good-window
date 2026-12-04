import AsyncStorage from "@react-native-async-storage/async-storage";
import type { Activity, Forecast } from "@/api/types";

// Last-known forecast per place and activity. Shown offline with its fetch time.
// Stored in AsyncStorage: it is not a secret, and it can be rebuilt from the server.
export type CachedForecast = { savedAt: string; forecast: Forecast };

const key = (locationId: string, activity: Activity) => `gw.forecast.v1:${locationId}:${activity}`;

export async function readForecastCache(locationId: string, activity: Activity): Promise<CachedForecast | null> {
  const raw = await AsyncStorage.getItem(key(locationId, activity));
  if (!raw) return null;
  try {
    return JSON.parse(raw) as CachedForecast;
  } catch {
    await AsyncStorage.removeItem(key(locationId, activity));
    return null;
  }
}

export async function writeForecastCache(forecast: Forecast, savedAt = new Date().toISOString()): Promise<void> {
  await AsyncStorage.setItem(
    key(forecast.location.id, forecast.activity),
    JSON.stringify({ savedAt, forecast } satisfies CachedForecast),
  );
}
