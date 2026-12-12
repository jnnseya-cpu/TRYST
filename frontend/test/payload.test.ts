import { describe, expect, it } from "vitest";
import { parsePayload, payloadStrings, validPayload } from "../lib/payload";

const meet = { v: 1, type: "meet", meet_id: "mt_abc-123", place: "The Crown", start: "2026-12-12T19:00:00.000Z", end: "2026-12-12T21:00:00.000Z", door: "AAAAAAAAAAAAAAAAAAAAAA==" };

describe("decrypted payload validation", () => {
  it("accepts well-formed text and meet payloads", () => {
    expect(parsePayload(JSON.stringify({ v: 1, type: "text", text: "hi" }))).toEqual({ v: 1, type: "text", text: "hi" });
    expect(validPayload(meet)).toEqual(meet);
    expect(validPayload({ ...meet, note: "by the bar" })).toEqual({ ...meet, note: "by the bar" });
  });
  it("rejects anything a modified client could use to break rendering", () => {
    const bad: unknown[] = [
      { v: 1, type: "text", text: { x: 1 } },
      { v: 1, type: "text", text: ["a"] },
      { v: 1, type: "text", text: "a".repeat(4001) },
      { v: 1, type: "text", text: "hi", extra: 1 },
      { v: 2, type: "text", text: "hi" },
      { v: 1, type: "image", text: "hi" },
      { v: 1, type: "meet" },
      { ...meet, meet_id: "../../v1/account" },
      { ...meet, meet_id: "a".repeat(65) },
      { ...meet, place: { toString: 1 } },
      { ...meet, start: "not a date" },
      { ...meet, door: "!!!" },
      { ...meet, note: 5 },
      null, 5, "text", [],
    ];
    for (const b of bad) expect(validPayload(b), JSON.stringify(b)).toBeNull();
    expect(parsePayload("not json")).toBeNull();
    expect(parsePayload("null")).toBeNull();
  });
  it("lists every readable string for the safety check", () => {
    expect(payloadStrings({ v: 1, type: "text", text: "a" })).toEqual(["a"]);
    expect(payloadStrings({ ...(meet as unknown as import("../lib/payload").MeetPayload), note: "n" })).toEqual(["The Crown", "n"]);
  });
});
