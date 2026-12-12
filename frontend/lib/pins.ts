// Trust on first use for the device keys in a conversation (key-substitution defence).
// The server lists the devices to encrypt for; this browser remembers the keys it has seen
// for each thread and won't encrypt to a key it hasn't seen until the member has been told
// and has said to go ahead. Pure functions here; storage is in threads.ts.

export type DeviceKey = { id: string; jwk: JsonWebKey };
/** Fingerprints of accepted keys: theirs (the other member) and mine (my other devices). */
export type Pins = { theirs: string[]; mine: string[] };

export function fingerprint(d: DeviceKey): string {
  const j = d.jwk ?? {};
  return [d.id, j.kty, j.crv, j.x, j.y].map((v) => String(v ?? "")).join("|");
}

/**
 * Compares the server's device list with what this browser has accepted. A side with
 * nothing pinned yet is pinned as it is (first use). Returns the updated pins and the
 * devices that are new or have a changed key since they were accepted.
 */
export function reviewDevices(pins: Pins | undefined, theirs: DeviceKey[], mine: DeviceKey[], myDeviceId: string): { pins: Pins; added: DeviceKey[] } {
  const others = mine.filter((d) => d.id !== myDeviceId);
  const next: Pins = { theirs: [...(pins?.theirs ?? [])], mine: [...(pins?.mine ?? [])] };
  const added: DeviceKey[] = [];
  const side = (list: DeviceKey[], key: "theirs" | "mine") => {
    // "mine" is pinned from the first look even when empty, so a device added later is flagged.
    const first = key === "theirs" ? next.theirs.length === 0 : pins === undefined;
    if (first) {
      next[key] = list.map(fingerprint);
      return;
    }
    for (const d of list) if (!next[key].includes(fingerprint(d))) added.push(d);
  };
  side(theirs, "theirs");
  side(others, "mine");
  return { pins: next, added };
}

/** Accepts the given devices after the member has acknowledged them. */
export function acceptDevices(pins: Pins, theirs: DeviceKey[], accepted: DeviceKey[]): Pins {
  const theirIds = new Set(theirs.map(fingerprint));
  const next: Pins = { theirs: [...pins.theirs], mine: [...pins.mine] };
  for (const d of accepted) {
    const f = fingerprint(d);
    const key = theirIds.has(f) ? "theirs" : "mine";
    if (!next[key].includes(f)) next[key].push(f);
  }
  return next;
}
