// Leaving without a trace on this device (burn, account deletion, "sign out and forget this
// device"). Each step is best effort: one failing must not stop the others.
import { api, getToken, setToken } from "./api";
import { forgetDevice } from "./e2ee";

async function step(fn: () => Promise<unknown> | unknown): Promise<void> {
  try {
    await fn();
  } catch {
    /* keep going */
  }
}

/** Removes everything TRYST keeps in this browser. Call after any server-side sign-out. */
export async function wipeDevice(): Promise<void> {
  if (typeof navigator !== "undefined" && "serviceWorker" in navigator) {
    await step(async () => {
      const regs = await navigator.serviceWorker.getRegistrations();
      for (const reg of regs) {
        await step(async () => {
          const sub = await reg.pushManager?.getSubscription();
          if (sub) {
            const token = getToken();
            if (token) await step(() => api("/v1/notifications/push", { method: "DELETE", token, body: { endpoint: sub.endpoint } }));
            await sub.unsubscribe();
          }
        });
        await step(() => reg.unregister());
      }
    });
  }
  if (typeof caches !== "undefined") {
    await step(async () => {
      for (const name of await caches.keys()) await step(() => caches.delete(name));
    });
  }
  await step(() => forgetDevice());
  setToken(null);
  await step(() => {
    localStorage.removeItem("tryst.device");
    localStorage.clear();
  });
  await step(() => sessionStorage.clear());
}
