import * as SecureStore from "expo-secure-store";
import { ApiError, ensureSession, request, clearSession } from "@/api/client";

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

let fetchMock: jest.Mock;
beforeEach(async () => {
  await clearSession();
  fetchMock = jest.fn();
  global.fetch = fetchMock as unknown as typeof fetch;
});

const tokens = (n: number) => ({
  user_id: "u", token_type: "Bearer", access_token: `access-${n}`, access_expires_in: 900,
  refresh_token: `refresh-${n}-xxxxxxxxxxxxxxxxxxxxxxxxxxxx`,
});

it("creates an anonymous session once and stores the tokens", async () => {
  fetchMock.mockResolvedValueOnce(json(201, tokens(1)));
  await ensureSession();
  await ensureSession(); // a second call must not create another account
  expect(fetchMock).toHaveBeenCalledTimes(1);
  expect(await SecureStore.getItemAsync("gw.refresh")).toBe("refresh-1-xxxxxxxxxxxxxxxxxxxxxxxxxxxx");
});

it("refreshes once on 401 and retries with the new token", async () => {
  await SecureStore.setItemAsync("gw.access", "old");
  await SecureStore.setItemAsync("gw.refresh", "refresh-0-xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx");
  fetchMock
    .mockResolvedValueOnce(json(401, { error: { code: "unauthorized", message: "no" } }))
    .mockResolvedValueOnce(json(200, tokens(2)))
    .mockResolvedValueOnce(json(200, { items: [] }));
  await expect(request("GET", "/v1/locations")).resolves.toEqual({ items: [] });
  expect(fetchMock.mock.calls[2][1].headers.Authorization).toBe("Bearer access-2");
});

it("shares one refresh between concurrent 401s so rotation never races", async () => {
  await SecureStore.setItemAsync("gw.access", "old");
  await SecureStore.setItemAsync("gw.refresh", "refresh-0-xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx");
  let refreshes = 0;
  fetchMock.mockImplementation(async (url: string, init: { headers: Record<string, string> }) => {
    if (url.endsWith("/v1/auth/refresh")) {
      refreshes++;
      return json(200, tokens(3));
    }
    return init.headers.Authorization === "Bearer access-3"
      ? json(200, { ok: true })
      : json(401, { error: { code: "unauthorized", message: "x" } });
  });
  await Promise.all([request("GET", "/a"), request("GET", "/b"), request("GET", "/c")]);
  expect(refreshes).toBe(1);
});

it("clears the session when the refresh token is rejected", async () => {
  await SecureStore.setItemAsync("gw.access", "old");
  await SecureStore.setItemAsync("gw.refresh", "refresh-0-xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx");
  fetchMock
    .mockResolvedValueOnce(json(401, { error: { code: "unauthorized", message: "no" } }))
    .mockResolvedValueOnce(json(401, { error: { code: "unauthorized", message: "no" } }));
  await expect(request("GET", "/v1/me")).rejects.toBeInstanceOf(ApiError);
  expect(await SecureStore.getItemAsync("gw.refresh")).toBeNull();
});

it("maps server errors to ApiError with the request id", async () => {
  await SecureStore.setItemAsync("gw.access", "t");
  fetchMock.mockResolvedValueOnce(
    json(422, { error: { code: "limit", message: "You can save up to 10 saved places.", request_id: "r-1" } }),
  );
  await expect(request("POST", "/v1/locations", {})).rejects.toMatchObject({ status: 422, code: "limit", requestId: "r-1" });
});
