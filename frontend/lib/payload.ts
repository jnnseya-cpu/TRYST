// Decrypted message payloads come from the other member's client, which may be modified.
// Nothing is trusted: a payload must match one known shape exactly, every field a bounded
// string, or it is shown as an unreadable message instead.
export type MeetPayload = { v: 1; type: "meet"; meet_id: string; place: string; start: string; end: string; door: string; note?: string };
export type Payload = { v: 1; type: "text"; text: string } | MeetPayload;

export const LIMITS = { text: 4000, place: 200, date: 40, door: 64, note: 1000 } as const;
const MEET_ID = /^[A-Za-z0-9_-]{1,64}$/;
const B64 = /^[A-Za-z0-9+/]+={0,2}$/;

const str = (v: unknown, max: number): v is string => typeof v === "string" && v.length <= max;
const keysOnly = (o: object, allowed: string[]) => Object.keys(o).every((k) => allowed.includes(k));
const isDate = (v: unknown): v is string => str(v, LIMITS.date) && v.length > 0 && !Number.isNaN(Date.parse(v));

/** Returns the payload if it is exactly a known, well-formed shape; otherwise null. */
export function validPayload(raw: unknown): Payload | null {
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return null;
  const o = raw as Record<string, unknown>;
  if (o.v !== 1) return null;
  if (o.type === "text") {
    if (!keysOnly(o, ["v", "type", "text"]) || !str(o.text, LIMITS.text)) return null;
    return { v: 1, type: "text", text: o.text };
  }
  if (o.type === "meet") {
    if (!keysOnly(o, ["v", "type", "meet_id", "place", "start", "end", "door", "note"])) return null;
    if (typeof o.meet_id !== "string" || !MEET_ID.test(o.meet_id)) return null;
    if (!str(o.place, LIMITS.place) || !isDate(o.start) || !isDate(o.end)) return null;
    if (!str(o.door, LIMITS.door) || o.door.length % 4 !== 0 || !B64.test(o.door)) return null;
    if (o.note !== undefined && !str(o.note, LIMITS.note)) return null;
    const p: MeetPayload = { v: 1, type: "meet", meet_id: o.meet_id, place: o.place, start: o.start, end: o.end, door: o.door };
    if (o.note !== undefined) p.note = o.note as string;
    return p;
  }
  return null;
}

/** Parses decrypted text; null when it isn't JSON or isn't a valid payload. */
export function parsePayload(text: string): Payload | null {
  try {
    return validPayload(JSON.parse(text));
  } catch {
    return null;
  }
}

/** Every piece of text in a payload the member will read, for the on-device safety check. */
export function payloadStrings(p: Payload): string[] {
  if (p.type === "text") return [p.text];
  return [p.place, ...(p.note ? [p.note] : [])];
}
