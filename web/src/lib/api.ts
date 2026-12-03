import type { AuthResponse } from "./types";

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string) {
    super(message);
  }
}

let accessToken: string | null = null;
let onSignedOut: () => void = () => {};
let onRefreshed: (r: AuthResponse) => void = () => {};

export function setAuthHandlers(h: { signedOut: () => void; refreshed: (r: AuthResponse) => void }) {
  onSignedOut = h.signedOut;
  onRefreshed = h.refreshed;
}
export const setToken = (t: string | null) => (accessToken = t);
export const getToken = () => accessToken;

// One refresh at a time: concurrent 401s all wait for the same rotation.
let refreshing: Promise<AuthResponse | null> | null = null;
export function refreshSession(): Promise<AuthResponse | null> {
  refreshing ??= fetch("/api/v1/auth/refresh", { method: "POST", credentials: "same-origin" })
    .then(async (res) => {
      if (!res.ok || res.status === 204) return null;
      const r = (await res.json()) as AuthResponse;
      accessToken = r.accessToken;
      onRefreshed(r);
      return r;
    })
    .catch(() => null)
    .finally(() => setTimeout(() => (refreshing = null), 0));
  return refreshing;
}

type Opts = { method?: string; body?: unknown; form?: FormData; headers?: Record<string, string>; signal?: AbortSignal };

export async function api<T>(path: string, opts: Opts = {}, retried = false): Promise<T> {
  const headers: Record<string, string> = { ...opts.headers };
  if (accessToken) headers.Authorization = `Bearer ${accessToken}`;
  let body: BodyInit | undefined;
  if (opts.form) body = opts.form;
  else if (opts.body !== undefined) {
    headers["Content-Type"] = "application/json";
    body = JSON.stringify(opts.body);
  }
  const res = await fetch(`/api/v1${path}`, {
    method: opts.method ?? (body ? "POST" : "GET"),
    headers,
    body,
    credentials: "same-origin",
    signal: opts.signal,
  });
  if (res.status === 401 && !retried && !path.startsWith("/auth/")) {
    const r = await refreshSession();
    if (r) return api<T>(path, opts, true);
    accessToken = null;
    onSignedOut();
  }
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    const e = data?.error;
    throw new ApiError(res.status, e?.code ?? "HTTP_" + res.status, e?.message ?? "Something went wrong. Try again.");
  }
  return data as T;
}

export const errorMessage = (e: unknown) => (e instanceof Error ? e.message : "Something went wrong. Try again.");
