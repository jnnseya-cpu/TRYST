"use client";

// If a conversation can't be shown (for example a malformed message), the member can still
// block and report, or leave. Nothing about the error is shown or sent.
import { useState } from "react";
import { useParams } from "next/navigation";
import { Shell } from "@/components/Shell";
import { api, getToken, problemTitle } from "@/lib/api";
import { Report } from "./Report";
import "../../profile/profile.css";
import "../messages.css";

export default function ConversationError({ reset }: { error: Error; reset?: () => void }) {
  const { id } = useParams<{ id: string }>();
  const [reporting, setReporting] = useState(false);
  const [blocked, setBlocked] = useState(false);
  const [msg, setMsg] = useState("");

  async function doBlock() {
    const r = await api(`/v1/threads/${id}/block`, { method: "POST", token: getToken() });
    if (r.status === 200) setBlocked(true);
    else setMsg(problemTitle(r.data));
  }

  async function block() {
    if (!confirm("Block and close this conversation? They won't be told why, and you won't see each other again.")) return;
    await doBlock();
  }

  return (
    <Shell>
      <h1>This conversation couldn&rsquo;t be shown</h1>
      <p>Something in it couldn&rsquo;t be displayed on this device. You can still block or report the other member.</p>
      {blocked && <p role="status">Blocked. This conversation has ended.</p>}
      {msg && <p role="alert">{msg}</p>}
      <section className="pf-section ms-tools">
        {!blocked && <button type="button" className="ms-block" onClick={block}>Block</button>}
        {!reporting && <button type="button" className="ms-block" onClick={() => setReporting(true)}>Report</button>}
        {reset && <button type="button" className="ms-block" onClick={() => reset()}>Try again</button>}
      </section>
      {reporting && <Report threadId={id} name="this member" items={[]} canBlock={!blocked} onBlock={doBlock} onClose={() => setReporting(false)} />}
      <p><a href="/messages">All messages</a></p>
    </Shell>
  );
}
