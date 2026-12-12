"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useParams } from "next/navigation";
import { Shell } from "@/components/Shell";
import { useGuarded } from "@/components/StepUp";
import { api, getToken, problemTitle } from "@/lib/api";
import { check, MODEL } from "@/lib/guardian";
import { imageURL } from "@/lib/profile";
import { payloadStrings } from "@/lib/payload";
import { acknowledgeDevices, readSince, registerDeviceRequest, sendPayload, threadDetail, unacknowledgedDevices, type DeviceKey, type ThreadDetail, type Shown, type ThreadView } from "@/lib/threads";
import { Report } from "./Report";
import "../../profile/profile.css";
import "../messages.css";

function bannerFor(kind: string) {
  if (kind === "fraud") return "This message asks for money, gift cards or an investment. Members never need to send money to meet. Don't send any.";
  if (kind === "extortion") return "This looks like a threat. We've paused the conversation for our safety team. Don't pay. You can report it and we'll help.";
  return "We've paused this conversation for our safety team.";
}

export default function Conversation() {
  const { id } = useParams<{ id: string }>();
  const [thread, setThread] = useState<ThreadView | null>(null);
  const [items, setItems] = useState<Shown[]>([]);
  const [text, setText] = useState("");
  const sending = useRef(false);
  const [error, setError] = useState("");
  const [banners, setBanners] = useState<string[]>([]);
  const [photo, setPhoto] = useState<string | null>(null);
  const [missing, setMissing] = useState(false);
  const [reporting, setReporting] = useState(false);
  const [suspended, setSuspended] = useState(false);
  const [newDevices, setNewDevices] = useState<DeviceKey[]>([]);
  // A second device needs the member to confirm it's them before it can read messages.
  const { guarded, prompt: deviceStepUp } = useGuarded("Letting this device read your messages is protected.", setError);
  const detail = useRef<ThreadDetail | null>(null);
  const last = useRef(0);
  const flagged = useRef(new Set<number>());
  const stopped = useRef(false);
  const busy = useRef(false);

  const refresh = useCallback(async () => {
    if (stopped.current || busy.current) return;
    busy.current = true;
    try {
      const d = await threadDetail(id);
      if (d.status === 401) {
        stopped.current = true; // signed out: stop asking
        return;
      }
      if (d.status === 403) return setSuspended(true);
      if (d.status !== 200) return setMissing(true);
      setThread(d.data.thread);
      detail.current = d.data;
      setNewDevices(await unacknowledgedDevices(id, d.data));
      const fresh = await readSince(id, last.current);
      if (fresh.length) {
        last.current = fresh[fresh.length - 1].seq;
        setItems((prev) => [...prev, ...fresh]);
        for (const m of fresh) {
          if (m.mine || !m.payload || flagged.current.has(m.seq)) continue;
          // Every piece of text the member will read, not only plain messages.
          const kinds = new Set(payloadStrings(m.payload).flatMap((t) => check(t).map((x) => x.kind)));
          for (const kind of kinds) {
            flagged.current.add(m.seq);
            setBanners((b) => (b.includes(bannerFor(kind)) ? b : [...b, bannerFor(kind)]));
            await api(`/v1/threads/${id}/signal`, { method: "POST", token: getToken(), body: { kind, model: MODEL, about: "received" } });
          }
        }
      }
    } finally {
      busy.current = false;
    }
  }, [id]);

  useEffect(() => {
    stopped.current = false;
    guarded(registerDeviceRequest, () => refresh()).finally(refresh);
    imageURL(`/v1/threads/${id}/photo`).then(setPhoto);
    // Poll only while the page is on screen; catch up as soon as it is shown again.
    const t = setInterval(() => { if (!document.hidden) refresh(); }, 3000);
    const onShow = () => { if (!document.hidden) refresh(); };
    document.addEventListener("visibilitychange", onShow);
    return () => {
      clearInterval(t);
      document.removeEventListener("visibilitychange", onShow);
    };
  }, [id, refresh]);

  async function acceptNewDevices() {
    if (!detail.current) return;
    await acknowledgeDevices(id, detail.current, newDevices);
    setNewDevices([]);
    setError("");
  }

  async function send() {
    const body = text.trim();
    if (!body) return;
    const s = check(body).find((x) => x.kind === "child_safety");
    if (s) {
      setError("This message can't be sent.");
      await api(`/v1/threads/${id}/signal`, { method: "POST", token: getToken(), body: { kind: s.kind, model: MODEL, about: "blocked_send" } });
      return;
    }
    if (sending.current) return; // a double tap sends once
    sending.current = true;
    setText(""); // cleared as it's sent, so a late reply can't wipe what's typed next
    const r = await sendPayload(id, { v: 1, type: "text", text: body });
    sending.current = false;
    if (!r.ok) {
      setText((now) => now || body); // give the unsent text back
      if (r.newDevice) refresh();
      return setError(r.error ?? "Not sent.");
    }
    setError("");
    refresh();
  }

  async function block() {
    if (!confirm("Block and close this conversation? They won't be told why, and you won't see each other again.")) return;
    await doBlock();
  }

  async function doBlock() {
    const r = await api<{ thread: ThreadView }>(`/v1/threads/${id}/block`, { method: "POST", token: getToken() });
    if (r.status === 200) setThread(r.data.thread);
    else setError(problemTitle(r.data));
  }

  async function retention(days: number) {
    const r = await api<{ thread: ThreadView }>(`/v1/threads/${id}/retention`, { method: "PUT", token: getToken(), body: { days } });
    if (r.status === 200) setThread(r.data.thread);
  }

  if (suspended) return <Shell><h1>Account paused</h1><p>Your account is paused while our safety team takes a look. You can see more, and appeal, from your account page.</p><a className="button inline" href="/account">Your account</a></Shell>;
  if (missing) return <Shell><h1>Conversation not available</h1><a href="/messages">All messages</a></Shell>;
  if (!thread) return <Shell><p>Loading…</p></Shell>;
  const open = thread.state === "normal";

  return (
    <Shell wide>
      <header className="ms-head">
        <div className="ms-face">{photo ? <img src={photo} alt={`${thread.name}, main photo`} /> : <div className="pf-placeholder" />}</div>
        <div>
          <p className="eyebrow">Private conversation</p>
          <h1 className="ms-title">{thread.name}{thread.age !== null && <span>, {thread.age}</span>}</h1>
          <p className="note">Encrypted on your devices. Messages disappear after {thread.retention_days} days.</p>
        </div>
      </header>

      {deviceStepUp}
      {banners.map((b) => <p key={b} role="alert" className="ms-banner">{b}</p>)}
      {newDevices.length > 0 && (
        <section role="alert" className="ms-banner" data-testid="new-device">
          <p><strong>A new device was added to this conversation.</strong> It may be a new phone or browser of theirs, or one of yours. If you didn&rsquo;t expect this, don&rsquo;t send anything personal until you&rsquo;ve checked with them another way, and report it if something seems wrong.</p>
          <p>New messages won&rsquo;t be sent to this device until you confirm.</p>
          <button type="button" className="button ghost inline" onClick={acceptNewDevices}>I understand, continue</button>
        </section>
      )}
      {thread.state === "frozen" && <p role="status" className="ms-banner">This conversation is paused while our safety team takes a look.</p>}
      {thread.state === "closed" && <p role="status" className="ms-banner">This conversation has ended.</p>}

      <ol className="ms-thread" data-testid="messages">
        {items.length === 0 && <li className="ms-empty">You both said yes. Say hello, and agree somewhere public for a first meet.</li>}
        {items.map((m) => (
          <li key={m.seq} className={m.mine ? "is-mine" : ""} data-testid="message">
            {m.unreadable ? (
              <span className="ms-locked">This message couldn&rsquo;t be shown.</span>
            ) : m.payload === null ? (
              <span className="ms-locked">Sent before this device was linked.</span>
            ) : m.payload.type === "text" ? (
              <span>{m.payload.text}</span>
            ) : (
              <span className="ms-meet">Meet proposed: {m.payload.place}, {new Date(m.payload.start).toLocaleString([], { weekday: "short", hour: "2-digit", minute: "2-digit" })}. <a href={`/messages/${id}/meet`}>Open</a></span>
            )}
          </li>
        ))}
      </ol>

      {open && (
        <form className="ms-compose" onSubmit={(e) => { e.preventDefault(); send(); }}>
          <label htmlFor="msg" className="ms-sr">Message</label>
          <textarea id="msg" className="input ms-input" rows={2} value={text} maxLength={2000} onChange={(e) => setText(e.target.value)} placeholder="Write a message" />
          <button type="submit" className="button inline">Send</button>
        </form>
      )}
      {error && <p role="alert">{error}</p>}

      <section className="pf-section ms-tools">
        <a className="button ghost inline" href={`/messages/${id}/meet`}>Plan a safe meet</a>
        <label className="ms-retain">Keep messages for
          <select className="input pf-select" value={thread.retention_days} onChange={(e) => retention(Number(e.target.value))}>
            {[7, 30, 90].map((d) => <option key={d} value={d}>{d} days</option>)}
          </select>
        </label>
        {open && <button type="button" className="ms-block" onClick={block}>Block</button>}
        {!reporting && <button type="button" className="ms-block" onClick={() => setReporting(true)}>Report</button>}
      </section>
      {reporting && <Report threadId={id} name={thread.name} items={items} canBlock={open} onBlock={doBlock} onClose={() => setReporting(false)} />}
      <p><a href="/messages">All messages</a></p>
    </Shell>
  );
}
