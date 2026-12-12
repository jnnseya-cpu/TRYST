"use client";

import { useEffect, useState } from "react";
import { Shell } from "@/components/Shell";
import { api, getToken, setToken } from "@/lib/api";
import { notices } from "@/lib/notify";
import { wipeDevice } from "@/lib/wipe";
import { DataRights } from "./DataRights";
import { Devices } from "./Devices";
import { Consents } from "./Consents";
import { Discretion } from "./Discretion";
import { Notifications } from "./Notifications";
import { Standing } from "./Standing";

type Me = {
  session_kind: string; surface: string; tier: string; passkeys: number; expires_at: string;
  recovery_pending?: { state: string; hold_until?: string } | null;
};

export default function Account() {
  const [me, setMe] = useState<Me | null>(null);
  const [checked, setChecked] = useState(false);
  const [unread, setUnread] = useState(0);

  useEffect(() => {
    api<Me>("/v1/me", { token: getToken() }).then((r) => {
      if (r.status === 200) setMe(r.data);
      setChecked(true);
    });
    notices().then((r) => r.status === 200 && setUnread(r.data.unread));
  }, []);

  async function cancelRecovery() {
    const r = await api("/v1/auth/recovery/cancel", { method: "POST", token: getToken() });
    if (r.status === 200 && me) setMe({ ...me, recovery_pending: null });
  }

  async function signOut() {
    await api("/v1/auth/logout", { method: "POST", token: getToken() });
    setToken(null);
    window.location.assign("/");
  }

  /** Signs this session out and removes this device's keys, notifications and stored data. */
  async function signOutAndForget() {
    const token = getToken();
    await wipeDevice(); // uses the session first to drop this browser's push endpoint
    await api("/v1/auth/logout", { method: "POST", token });
    window.location.replace("/");
  }

  async function burn() {
    await api("/v1/burn", { method: "POST", token: getToken() });
    await wipeDevice();
    window.location.replace("/");
  }

  if (!checked) return <Shell><p>Loading…</p></Shell>;
  if (!me) {
    return (
      <Shell>
        <h1>Signed out</h1>
        <a className="button" href="/sign-in">Sign in</a>
      </Shell>
    );
  }
  return (
    <Shell>
      <p className="eyebrow">Your account</p>
      <h1>Signed in</h1>
      {me.recovery_pending && (
        <section className="card" role="alert" data-testid="recovery-banner">
          <h2>Someone is recovering this account</h2>
          <p>
            {me.recovery_pending.hold_until
              ? `If it goes ahead, every device will be signed out on ${new Date(me.recovery_pending.hold_until).toLocaleString("en-GB")}.`
              : "They haven't finished the identity checks yet."}{" "}
            If this isn&rsquo;t you, cancel it now.
          </p>
          <button type="button" className="button" onClick={cancelRecovery}>Cancel recovery</button>
        </section>
      )}
      <section className="card" data-testid="session">
        <p>Signed in with two checks ({me.surface === "desktop" ? "computer" : "phone"}).</p>
        <p className="note">Passkeys registered: {me.passkeys} · Verification: {me.tier}</p>
      </section>
      {me.tier !== "V2" && me.tier !== "V3" && (
        <a className="button" href="/verify" style={{ marginBottom: "0.8rem" }} data-testid="verify-link">Verify your account</a>
      )}
      <Standing />
      <a className="button ghost" href="/notices" style={{ marginBottom: "0.8rem" }} data-testid="notices-link">Notices{unread > 0 ? ` (${unread})` : ""}</a>
      <a className="button" href="/introductions" style={{ marginBottom: "0.8rem" }}>Today&rsquo;s introductions</a>
      <a className="button" href="/tonight" style={{ marginBottom: "0.8rem" }}>Free tonight?</a>
      <a className="button ghost" href="/messages" style={{ marginBottom: "0.8rem" }}>Messages</a>
      <a className="button ghost" href="/profile" style={{ marginBottom: "0.8rem" }}>Your profile and photos</a>
      <a className="button ghost" href="/billing" style={{ marginBottom: "0.8rem" }}>Plans and Keys</a>
      <button type="button" className="button ghost" onClick={signOut}>Sign out</button>
      <button type="button" className="button ghost" onClick={signOutAndForget}>Sign out and forget this device</button>
      <p className="note">Forgetting this device removes its message keys and notifications. Messages already sent can&rsquo;t be read here again.</p>
      <p />
      <button type="button" className="button ghost" onClick={burn}>Burn: sign out everywhere and wipe this device</button>
      <Discretion />
      <Devices />
      <Consents />
      <Notifications />
      <DataRights />
    </Shell>
  );
}
