import * as SecureStore from "expo-secure-store";
import type { AuthTokens } from "./types";

const ACCESS_KEY = "gw.access";
const REFRESH_KEY = "gw.refresh";

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly requestId?: string,
  ) {
    super(message);
  }
}

// Thrown when the server cannot be reached. Screens use it to fall back to cached data.
export class NetworkError extends Error {
  constructor() {
    super("Network unavailable");
  }
}

export const API_URL = process.env.EXPO_PUBLIC_API_URL ?? "http://localhost:8080";

let accessToken: string | null = null;
let refreshing: Promise<boolean> | null = null;

async function storeTokens(t: AuthTokens) {
  accessToken = t.access_token;
  await SecureStore.setItemAsync(ACCESS_KEY, t.access_token);
  await SecureStore.setItemAsync(REFRESH_KEY, t.refresh_token);
}

export async function clearSession() {
  accessToken = null;
  await SecureStore.deleteItemAsync(ACCESS_KEY);
  await SecureStore.deleteItemAsync(REFRESH_KEY);
}

async function send(method: string, path: string, body: unknown, token: string | null): Promise<Response> {
  const headers: Record<string, string> = { Accept: "application/json" };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (token) headers.Authorization = `Bearer ${token}`;
  try {
    return await fetch(API_URL + path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new NetworkError();
  }
}

// Exchanges the refresh token once. Concurrent callers share one request, so rotation never races.
function refresh(): Promise<boolean> {
  if (!refreshing) {
    refreshing = (async () => {
      const current = await SecureStore.getItemAsync(REFRESH_KEY);
      if (!current) return false;
      const res = await send("POST", "/v1/auth/refresh", { refresh_token: current }, null);
      if (!res.ok) {
        await clearSession();
        return false;
      }
      await storeTokens((await res.json()) as AuthTokens);
      return true;
    })().finally(() => {
      refreshing = null;
    });
  }
  return refreshing;
}

async function toError(res: Response): Promise<ApiError> {
  let code = "http_error";
  let message = `Request failed (${res.status})`;
  let requestId: string | undefined;
  try {
    const j = (await res.json()) as { error?: { code?: string; message?: string; request_id?: string } };
    code = j.error?.code ?? code;
    message = j.error?.message ?? message;
    requestId = j.error?.request_id;
  } catch {
    // Non-JSON error body: keep the generic message.
  }
  return new ApiError(res.status, code, message, requestId);
}

// request sends an authenticated call. On 401 it refreshes once and retries.
export async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  if (accessToken === null) accessToken = await SecureStore.getItemAsync(ACCESS_KEY);
  let res = await send(method, path, body, accessToken);
  if (res.status === 401 && (await refresh())) {
    res = await send(method, path, body, accessToken);
  }
  if (!res.ok) throw await toError(res);
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

// ensureSession creates an anonymous account on first launch.
export async function ensureSession(): Promise<void> {
  if (await SecureStore.getItemAsync(REFRESH_KEY)) return;
  const res = await send("POST", "/v1/auth/anonymous", undefined, null);
  if (!res.ok) throw await toError(res);
  await storeTokens((await res.json()) as AuthTokens);
}
