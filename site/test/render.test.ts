// Post rendering must not pass raw HTML through, and JSON-LD must not be able to close its <script>.
import { describe, expect, it } from "vitest";
import { jsonLd, renderMarkdown } from "@/lib/posts";

describe("post rendering", () => {
  it("drops raw block and inline HTML", () => {
    const out = renderMarkdown('Hello <img src=x onerror="alert(1)"> there\n\n<script>alert(1)</script>\n\n<div onclick="x()">hi</div>\n');
    expect(out).not.toMatch(/<script|<img|onerror|onclick|<div/i);
    expect(out).toContain("Hello");
  });
  it("keeps ordinary Markdown and escapes text", () => {
    const out = renderMarkdown("**bold** and [a link](/blog/x/) and 1 < 2");
    expect(out).toContain("<strong>bold</strong>");
    expect(out).toContain('<a href="/blog/x/">a link</a>');
    expect(out).toContain("1 &lt; 2");
  });
  it("escapes < in JSON-LD", () => {
    const s = jsonLd({ headline: "</script><script>alert(1)</script>" });
    expect(s).not.toContain("<");
    expect(JSON.parse(s).headline).toBe("</script><script>alert(1)</script>");
  });
});
