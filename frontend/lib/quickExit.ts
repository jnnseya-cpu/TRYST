// Quick exit (FR-029): hide content and leave in < 500 ms, replacing history so Back does
// not return here. It also ends the session on the server (fire and forget, so leaving is
// never delayed). It cannot hide network or device history, and onboarding says so.

export const NEUTRAL_EXIT_URL = "https://www.bbc.co.uk/weather";
export const SESSION_KEY = "tryst.session";
export const LOGOUT_PATH = "/v1/auth/logout";

type FetchLike = (url: string, init: { method: string; keepalive: boolean; headers: Record<string, string>; cache?: RequestCache }) => unknown;

export interface ExitTarget {
  location: { replace(url: string): void };
  sessionStorage?: { clear(): void; getItem?(key: string): string | null };
  document?: { body?: { style: { visibility: string } } };
  fetch?: FetchLike;
}

export function quickExit(w: ExitTarget, url: string = NEUTRAL_EXIT_URL): void {
  if (w.document?.body) w.document.body.style.visibility = "hidden";
  try {
    const token = w.sessionStorage?.getItem?.(SESSION_KEY);
    if (token && w.fetch) {
      // keepalive lets the request finish after the page has gone.
      const p = w.fetch.call(w, LOGOUT_PATH, { method: "POST", keepalive: true, headers: { Authorization: `Bearer ${token}` }, cache: "no-store" });
      if (p && typeof (p as Promise<unknown>).catch === "function") (p as Promise<unknown>).catch(() => undefined);
    }
  } catch {
    /* leaving matters more */
  }
  try {
    w.sessionStorage?.clear();
  } catch {
    /* storage may be unavailable; leaving matters more */
  }
  w.location.replace(url);
}
