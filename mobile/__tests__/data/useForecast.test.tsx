import { renderHook, waitFor } from "@testing-library/react-native";
import AsyncStorage from "@react-native-async-storage/async-storage";
import { request, NetworkError } from "@/api/client";
import { useForecast } from "@/data/useForecast";
import { writeForecastCache } from "@/data/forecastCache";
import type { Forecast } from "@/api/types";

jest.mock("@/api/client", () => ({ ...jest.requireActual("@/api/client"), request: jest.fn() }));
const mockRequest = request as jest.Mock;

const forecast = (label: string) =>
  ({ location: { id: "loc-1", label, timezone: "Asia/Kolkata" }, activity: "walk", hours: [] }) as unknown as Forecast;

beforeEach(async () => {
  mockRequest.mockReset();
  await AsyncStorage.clear();
});

it("shows the server forecast and caches it when online", async () => {
  mockRequest.mockResolvedValue(forecast("Home (live)"));
  const { result } = renderHook(() => useForecast("loc-1", "walk"));
  await waitFor(() => expect(result.current.state.status).toBe("live"));
  expect(result.current.state.forecast?.location.label).toBe("Home (live)");
  const cached = await AsyncStorage.getItem("gw.forecast.v1:loc-1:walk");
  expect(cached).toContain("Home (live)");
});

it("falls back to the saved forecast, marked offline with its time, when the network is down", async () => {
  await writeForecastCache(forecast("Home (saved)"), "2026-12-04T10:05:00.000Z");
  mockRequest.mockRejectedValue(new NetworkError());
  const { result } = renderHook(() => useForecast("loc-1", "walk"));
  await waitFor(() => expect(result.current.state.status).toBe("offline"));
  expect(result.current.state.forecast?.location.label).toBe("Home (saved)");
  expect(result.current.state.savedAt).toBe("2026-12-04T10:05:00.000Z");
});

it("reports an error, not a blank screen, when offline with nothing saved", async () => {
  mockRequest.mockRejectedValue(new NetworkError());
  const { result } = renderHook(() => useForecast("loc-1", "walk"));
  await waitFor(() => expect(result.current.state.status).toBe("error"));
  expect(result.current.state).toMatchObject({ message: "No connection and nothing saved yet." });
});
