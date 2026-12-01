import { SITE_URL } from "@/lib/site";

export const dynamic = "force-static";

// RFC 9116: how to report a vulnerability (D-75). Reports go to GitHub's private
// vulnerability reporting, so they are never public before a fix. Rebuilt on every deploy,
// so Expires stays within a year.
export function GET() {
  const expires = new Date(Date.now() + 180 * 24 * 3600 * 1000).toISOString().replace(/\.\d{3}Z$/, "Z");
  const body = [
    "Contact: https://github.com/jnnseya-cpu/TRYST/security/advisories/new",
    `Expires: ${expires}`,
    "Preferred-Languages: en",
    `Canonical: ${SITE_URL}/.well-known/security.txt`,
    "Policy: https://github.com/jnnseya-cpu/TRYST/blob/HEAD/SECURITY.md",
    "",
  ].join("\n");
  return new Response(body, { headers: { "Content-Type": "text/plain; charset=utf-8" } });
}
