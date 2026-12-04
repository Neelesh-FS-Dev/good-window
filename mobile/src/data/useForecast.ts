import { useCallback, useEffect, useState } from "react";
import { request, NetworkError } from "@/api/client";
import type { Activity, Forecast } from "@/api/types";
import { readForecastCache, writeForecastCache } from "./forecastCache";

export type ForecastState =
  | { status: "loading"; forecast: null; savedAt: null }
  | { status: "live"; forecast: Forecast; savedAt: null }
  | { status: "offline"; forecast: Forecast; savedAt: string }
  | { status: "error"; forecast: null; savedAt: null; message: string };

// Shows the cached forecast immediately, then replaces it with the server's answer.
// If the network is down, the cached copy stays and is marked offline with its time.
export function useForecast(locationId: string, activity: Activity) {
  const [state, setState] = useState<ForecastState>({ status: "loading", forecast: null, savedAt: null });

  const load = useCallback(async () => {
    const cached = await readForecastCache(locationId, activity);
    if (cached) setState({ status: "offline", forecast: cached.forecast, savedAt: cached.savedAt });
    try {
      const fresh = await request<Forecast>(
        "GET",
        `/v1/locations/${locationId}/forecast?activity=${activity}`,
      );
      await writeForecastCache(fresh);
      setState({ status: "live", forecast: fresh, savedAt: null });
    } catch (e) {
      if (e instanceof NetworkError && cached) return; // keep the offline copy already shown
      const message = e instanceof NetworkError ? "No connection and nothing saved yet." : "Could not load the forecast.";
      setState((s) => (s.forecast ? s : { status: "error", forecast: null, savedAt: null, message }));
    }
  }, [locationId, activity]);

  useEffect(() => {
    load();
  }, [load]);

  return { state, reload: load };
}
