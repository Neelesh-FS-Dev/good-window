// Mirrors api/openapi/openapi.yaml. Keep in sync when the contract changes (CI contract checks run on the server side).
export type Activity = "walk" | "run" | "cycle" | "dining";
export type Tolerance = "strict" | "standard" | "relaxed";
export type Rating = "great" | "good" | "fair" | "poor" | "avoid";
export type Units = "metric" | "imperial";

export type AuthTokens = {
  user_id: string;
  token_type: "Bearer";
  access_token: string;
  access_expires_in: number;
  refresh_token: string;
};

export type Location = {
  id: string;
  label: string;
  latitude: number;
  longitude: number;
  display_name: string;
  timezone: string;
  position: number;
  created_at: string;
};

export type GeocodeResult = {
  name: string;
  admin1: string | null;
  country: string;
  latitude: number;
  longitude: number;
  timezone: string;
};

export type Window = {
  start: string;
  end: string;
  hours: number;
  mean_score: number;
  rating: Rating;
};

export type HourScore = {
  time: string;
  score: number | null;
  rating: Rating | null;
  partial: boolean;
  reasons: { code: string; message: string }[];
  factors: unknown | null;
  sunrise: string;
  sunset: string;
};

export type Forecast = {
  location: { id: string; label: string; timezone: string };
  activity: Activity;
  generated_at: string;
  scoring_version: string;
  horizon_hours: 48;
  source: {
    forecast_provider: string;
    forecast_fetched_at: string;
    air_quality_provider: string | null;
    air_quality_fetched_at: string | null;
    attribution: string[];
    stale: boolean;
  };
  best_window: Window | null;
  summary: string;
  windows: Window[];
  hours: HourScore[];
};

export type ActivitySetting = { activity: Activity; enabled: boolean; tolerance: Tolerance };
export type Preferences = {
  units: Units;
  timezone: string;
  quiet_hours: { enabled: boolean; start: string; end: string };
};
export type AlertSubscription = {
  id: string;
  location_id: string;
  activity: Activity;
  min_score: 50 | 60 | 70 | 80;
  min_hours: number;
  enabled: boolean;
  created_at: string;
};
export type Source = { id: string; role: string; name: string; attribution: string; license_url: string; url: string };
