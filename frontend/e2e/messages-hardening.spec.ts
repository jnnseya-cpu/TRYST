import { test, expect, type Page } from "@playwright/test";
import { seal } from "../lib/e2ee";
import { matched, member } from "./helpers";

// What a modified client or a dishonest server could try against a conversation.

const token = (p: Page) => p.evaluate(() => sessionStorage.getItem("tryst.session"));
const deviceId = (p: Page) =>
  p.evaluate(() => new Promise<string>((resolve, reject) => {
    const req = indexedDB.open("tryst-device");
    req.onerror = () => reject(req.error);
    req.onsuccess = () => {
      const r = req.result.transaction("keys").objectStore("keys").get("device");
      r.onsuccess = () => { resolve((r.result as { id: string }).id); req.result.close(); };
    };
  }));

test("messages: a malformed message from a modified client can't break the conversation", async ({ browser }) => {
  const tag = String(Date.now()).slice(-5);
  const A = `Iris${tag}`, B = `Moss${tag}`;
  const iris = await member(browser, A, "Islington", "photo-1.jpg");
  const moss = await member(browser, B, "Camden", "photo-2.jpg");
  const url = await matched(iris, A, moss, B);
  const threadId = url.split("/").pop()!;
  await moss.goto(url);
  await iris.goto(url);
  await expect(iris.getByText(/You both said yes/)).toBeVisible();

  // Moss's "client" encrypts payloads React can't render, for every device in the thread.
  const auth = { Authorization: `Bearer ${await token(moss)}` };
  const sender = await deviceId(moss);
  const d = await (await moss.request.get(`/v1/threads/${threadId}`, { headers: auth })).json();
  const devices = [...d.their_devices, ...d.my_devices];
  for (const [i, body] of [JSON.stringify({ v: 1, type: "text", text: { x: 1 } }), JSON.stringify({ v: 1, type: "meet", meet_id: "../x", place: [1], start: 1, end: 2, door: "!" }), "not json"].entries()) {
    const clientId = `m_bad${i}${tag}`;
    const envelopes = await seal(threadId, clientId, body, devices);
    const r = await moss.request.post(`/v1/threads/${threadId}/messages`, { headers: auth, data: { client_id: clientId, sender_device: sender, envelopes } });
    expect(r.status()).toBeLessThan(300);
  }

  await expect(iris.getByText("This message couldn’t be shown.")).toHaveCount(3, { timeout: 10_000 });
  await iris.reload();
  await expect(iris.getByText("This message couldn’t be shown.")).toHaveCount(3);
  await expect(iris.getByRole("button", { name: "Block" })).toBeVisible();
  await expect(iris.getByRole("button", { name: "Report" })).toBeVisible();
});

test("messages: a device key the member hasn't seen is held back until they confirm", async ({ browser }) => {
  const tag = String(Date.now()).slice(-5);
  const A = `Fern${tag}`, B = `Reed${tag}`;
  const fern = await member(browser, A, "Islington", "photo-3.jpg");
  const reed = await member(browser, B, "Camden", "photo-4.jpg");
  const url = await matched(fern, A, reed, B);
  const threadId = url.split("/").pop()!;
  await reed.goto(url);
  await fern.goto(url);
  await expect(fern.getByText(/You both said yes/)).toBeVisible();
  await expect(fern.getByTestId("new-device")).toHaveCount(0);

  // Simulate the server swapping Reed's key: Fern's browser has a different key pinned.
  await fern.evaluate((id) => new Promise<void>((resolve, reject) => {
    const req = indexedDB.open("tryst-device");
    req.onsuccess = () => {
      const tx = req.result.transaction("pins", "readwrite");
      tx.objectStore("pins").put({ theirs: ["dev_old|EC|P-256|x|y"], mine: [] }, `thread:${id}`);
      tx.oncomplete = () => { req.result.close(); resolve(); };
      tx.onerror = () => reject(tx.error);
    };
  }), threadId);
  await fern.reload();
  await expect(fern.getByTestId("new-device")).toContainText("A new device was added to this conversation");

  await fern.getByLabel("Message", { exact: true }).fill("Are we still on for Friday?");
  await fern.getByRole("button", { name: "Send" }).click();
  await expect(fern.locator("main").getByRole("alert").filter({ hasText: "confirm before sending" })).toBeVisible();
  await expect(fern.getByLabel("Message", { exact: true })).toHaveValue("Are we still on for Friday?");
  await expect(fern.getByTestId("message")).toHaveCount(0);

  await fern.getByRole("button", { name: "I understand, continue" }).click();
  await expect(fern.getByTestId("new-device")).toHaveCount(0);
  await fern.getByRole("button", { name: "Send" }).click();
  await expect(fern.getByTestId("message").last()).toContainText("still on for Friday");
  await expect(reed.getByTestId("message").last()).toContainText("still on for Friday", { timeout: 10_000 });
});
