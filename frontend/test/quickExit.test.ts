import { describe, expect, it, vi } from "vitest";
import { LOGOUT_PATH, NEUTRAL_EXIT_URL, quickExit } from "../lib/quickExit";

describe("quick exit (FR-029)", () => {
  it("hides content, clears session storage and replaces history", () => {
    const replace = vi.fn();
    const clear = vi.fn();
    const body = { style: { visibility: "visible" } };
    quickExit({ location: { replace }, sessionStorage: { clear }, document: { body } });
    expect(body.style.visibility).toBe("hidden");
    expect(clear).toHaveBeenCalled();
    expect(replace).toHaveBeenCalledWith(NEUTRAL_EXIT_URL);
  });
  it("still leaves if storage throws", () => {
    const replace = vi.fn();
    quickExit({ location: { replace }, sessionStorage: { clear: () => { throw new Error("blocked"); } } });
    expect(replace).toHaveBeenCalled();
  });
  it("ends the server session with a keepalive request before leaving", () => {
    const order: string[] = [];
    const fetch = vi.fn(() => { order.push("fetch"); return Promise.reject(new Error("offline")); });
    const replace = vi.fn(() => order.push("replace"));
    const store = { getItem: (k: string) => (k === "tryst.session" ? "tok123" : null), clear: vi.fn(() => order.push("clear")) };
    quickExit({ location: { replace }, sessionStorage: store, fetch });
    expect(fetch).toHaveBeenCalledWith(LOGOUT_PATH, expect.objectContaining({ method: "POST", keepalive: true, headers: { Authorization: "Bearer tok123" } }));
    expect(order).toEqual(["fetch", "clear", "replace"]);
  });
  it("skips the logout call when signed out, and still leaves if fetch throws", () => {
    const fetch = vi.fn();
    const replace = vi.fn();
    quickExit({ location: { replace }, sessionStorage: { getItem: () => null, clear: () => {} }, fetch });
    expect(fetch).not.toHaveBeenCalled();
    const replace2 = vi.fn();
    quickExit({ location: { replace: replace2 }, sessionStorage: { getItem: () => "t", clear: () => {} }, fetch: () => { throw new Error("x"); } });
    expect(replace2).toHaveBeenCalledWith(NEUTRAL_EXIT_URL);
  });
});
