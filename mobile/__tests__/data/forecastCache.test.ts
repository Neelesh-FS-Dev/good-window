import AsyncStorage from "@react-native-async-storage/async-storage";
import { readForecastCache, writeForecastCache } from "@/data/forecastCache";
import type { Forecast } from "@/api/types";

const fc = { location: { id: "loc-1", label: "Home", timezone: "Asia/Kolkata" }, activity: "walk" } as Forecast;

beforeEach(async () => {
  await AsyncStorage.clear();
});

it("round-trips a forecast with the time it was saved", async () => {
  await writeForecastCache(fc, "2026-12-04T10:00:00.000Z");
  const got = await readForecastCache("loc-1", "walk");
  expect(got?.savedAt).toBe("2026-12-04T10:00:00.000Z");
  expect(got?.forecast.location.label).toBe("Home");
});

it("keeps activities separate", async () => {
  await writeForecastCache(fc);
  expect(await readForecastCache("loc-1", "run")).toBeNull();
});

it("discards a corrupt entry instead of crashing", async () => {
  await AsyncStorage.setItem("gw.forecast.v1:loc-1:walk", "{not json");
  expect(await readForecastCache("loc-1", "walk")).toBeNull();
  expect(await AsyncStorage.getItem("gw.forecast.v1:loc-1:walk")).toBeNull();
});
