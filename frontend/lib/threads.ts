// Thread client: device registration, sending and reading end-to-end encrypted messages.
import { api, getToken } from "./api";
import { deviceIdentity, idbGet, idbPut, open, PINS, seal, type Envelope, type PublicDevice } from "./e2ee";
import { parsePayload, type MeetPayload, type Payload } from "./payload";
import { acceptDevices, reviewDevices, type DeviceKey, type Pins } from "./pins";

export type { MeetPayload, Payload, DeviceKey };
export type ThreadView = { id: string; name: string; age: number | null; state: "normal" | "frozen" | "closed"; retention_days: number; last_seq: number; last_at: string; created: string };
export type ThreadDetail = { thread: ThreadView; my_devices: DeviceKey[] | null; their_devices: DeviceKey[] | null };

/**
 * payload is null when the message can't be shown here: sent before this device was linked,
 * or (unreadable) it decrypted but isn't a well-formed message.
 */
export type Shown = { seq: number; mine: boolean; at: string; payload: Payload | null; unreadable?: boolean };

export const NEW_DEVICE_ERROR = "A new device was added to this conversation. Check the notice above and confirm before sending.";

/**
 * Registers this browser's message key. Adding a device when the member already has one
 * needs step-up (403 step_up_required): run it through useGuarded where the member can
 * answer the prompt.
 */
export async function registerDeviceRequest(): Promise<{ status: number; data: unknown }> {
  const me = await deviceIdentity();
  const pub = await crypto.subtle.exportKey("jwk", me.keys.publicKey);
  return api("/v1/devices/key", { method: "PUT", token: getToken(), body: { device_id: me.id, public_jwk: { kty: pub.kty, crv: pub.crv, x: pub.x, y: pub.y } } });
}

export async function registerDevice(): Promise<string> {
  const me = await deviceIdentity();
  await registerDeviceRequest();
  return me.id;
}

export async function threadDetail(id: string) {
  return api<ThreadDetail>(`/v1/threads/${id}`, { token: getToken() });
}

const pinKey = (threadId: string) => `thread:${threadId}`;

/**
 * Checks the server's device list for this thread against the keys this browser has
 * accepted (pinning them on first use). Returns the devices not yet acknowledged.
 */
export async function unacknowledgedDevices(threadId: string, d: ThreadDetail): Promise<DeviceKey[]> {
  const me = await deviceIdentity();
  const stored = await idbGet<Pins>(PINS, pinKey(threadId));
  const { pins, added } = reviewDevices(stored, d.their_devices ?? [], d.my_devices ?? [], me.id);
  if (JSON.stringify(pins) !== JSON.stringify(stored)) await idbPut(PINS, pinKey(threadId), pins);
  return added;
}

/** The member has seen the new-device notice and chose to continue with these devices. */
export async function acknowledgeDevices(threadId: string, d: ThreadDetail, devices: DeviceKey[]): Promise<void> {
  const stored = (await idbGet<Pins>(PINS, pinKey(threadId))) ?? { theirs: [], mine: [] };
  await idbPut(PINS, pinKey(threadId), acceptDevices(stored, d.their_devices ?? [], devices));
}

export async function sendPayload(threadId: string, payload: Payload): Promise<{ ok: boolean; error?: string; newDevice?: boolean }> {
  const me = await deviceIdentity();
  const d = await threadDetail(threadId);
  if (d.status !== 200) return { ok: false, error: "This conversation isn't available." };
  if (!(d.data.their_devices ?? []).length) return { ok: false, error: "They haven't opened their messages on a device yet. Try again shortly." };
  // Never encrypt to a key the member hasn't accepted (the server could have added it).
  if ((await unacknowledgedDevices(threadId, d.data)).length) return { ok: false, error: NEW_DEVICE_ERROR, newDevice: true };
  const devices: PublicDevice[] = [...(d.data.their_devices ?? []), ...(d.data.my_devices ?? [])].map((x) => ({ id: x.id, jwk: x.jwk }));
  const clientId = "m_" + crypto.randomUUID();
  let envelopes: Envelope[];
  try {
    envelopes = await seal(threadId, clientId, JSON.stringify(payload), devices);
  } catch {
    return { ok: false, error: "Not sent. Try again." };
  }
  const r = await api(`/v1/threads/${threadId}/messages`, { method: "POST", token: getToken(), body: { client_id: clientId, sender_device: me.id, envelopes } });
  if (r.status === 201 || r.status === 200) return { ok: true };
  return { ok: false, error: (r.data as { title?: string }).title ?? "Not sent. Try again." };
}

export async function readSince(threadId: string, after: number): Promise<Shown[]> {
  const me = await deviceIdentity();
  const r = await api<{ messages: { seq: number; client_id: string; mine: boolean; at: string; envelope: Envelope | null }[] }>(
    `/v1/threads/${threadId}/messages?device_id=${encodeURIComponent(me.id)}&after=${after}`,
    { token: getToken() },
  );
  if (r.status !== 200 || !Array.isArray(r.data.messages)) return [];
  const out: Shown[] = [];
  for (const m of r.data.messages) {
    let payload: Payload | null = null;
    let unreadable = false;
    if (m.envelope) {
      let text: string | null = null;
      try {
        text = await open(threadId, m.client_id, m.envelope, me.keys);
      } catch {
        text = null; // not for this device
      }
      if (text !== null) {
        payload = parsePayload(text);
        unreadable = payload === null;
      }
    }
    out.push({ seq: m.seq, mine: m.mine, at: m.at, payload, unreadable });
  }
  return out;
}
