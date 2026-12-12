import { describe, expect, it } from "vitest";
import { acceptDevices, fingerprint, reviewDevices, type DeviceKey } from "../lib/pins";

const key = (id: string, x: string): DeviceKey => ({ id, jwk: { kty: "EC", crv: "P-256", x, y: x + "y" } });
const ME = "dev_me";

describe("device key pinning (trust on first use)", () => {
  it("pins silently on first use, including before the other member has a device", () => {
    const a = reviewDevices(undefined, [], [key(ME, "m")], ME);
    expect(a.added).toEqual([]);
    const b = reviewDevices(a.pins, [key("dev_t", "t1")], [key(ME, "m")], ME);
    expect(b.added).toEqual([]);
    expect(b.pins.theirs).toEqual([fingerprint(key("dev_t", "t1"))]);
  });
  it("flags an added device and a replaced key until acknowledged", () => {
    const { pins } = reviewDevices(undefined, [key("dev_t", "t1")], [key(ME, "m")], ME);
    expect(reviewDevices(pins, [key("dev_t", "t1")], [key(ME, "m")], ME).added).toEqual([]);
    const added = reviewDevices(pins, [key("dev_t", "t1"), key("dev_evil", "e")], [key(ME, "m")], ME);
    expect(added.added).toEqual([key("dev_evil", "e")]);
    const replaced = reviewDevices(pins, [key("dev_t", "SWAPPED")], [key(ME, "m")], ME);
    expect(replaced.added).toEqual([key("dev_t", "SWAPPED")]);
    // A device slipped into "my devices" is flagged too.
    expect(reviewDevices(pins, [key("dev_t", "t1")], [key(ME, "m"), key("dev_x", "x")], ME).added).toEqual([key("dev_x", "x")]);
    // Acknowledged: no longer flagged.
    const ok = acceptDevices(added.pins, [key("dev_t", "t1"), key("dev_evil", "e")], added.added);
    expect(reviewDevices(ok, [key("dev_t", "t1"), key("dev_evil", "e")], [key(ME, "m")], ME).added).toEqual([]);
  });
  it("does not flag removals", () => {
    const { pins } = reviewDevices(undefined, [key("dev_t", "t1"), key("dev_t2", "t2")], [key(ME, "m")], ME);
    expect(reviewDevices(pins, [key("dev_t2", "t2")], [key(ME, "m")], ME).added).toEqual([]);
  });
});
