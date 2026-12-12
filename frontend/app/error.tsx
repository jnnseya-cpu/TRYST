"use client";

// Last-resort error screen: no details, a way back, and quick exit still works (layout).
import { Shell } from "@/components/Shell";

export default function AppError({ reset }: { error: Error; reset?: () => void }) {
  return (
    <Shell>
      <h1>Something went wrong</h1>
      <p>This page couldn&rsquo;t be shown. Try again, or go back.</p>
      {reset && <button type="button" className="button ghost inline" onClick={() => reset()}>Try again</button>}
      <p><a href="/account">Your account</a> · <a href="/messages">Messages</a></p>
    </Shell>
  );
}
