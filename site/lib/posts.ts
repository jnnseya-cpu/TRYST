// The blog is programmatic: every Markdown file in content/posts becomes a page, a card on
// the home page, an entry in its topic page, the sitemap and the RSS feed. Front matter
// (between --- lines) carries the facts each template needs.
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { Marked } from "marked";

// Posts are Markdown only: raw HTML (block or inline) is dropped, never passed through, so a
// post can't carry a script, an iframe or an event handler onto the page.
const md = new Marked({ renderer: { html: () => "" } });

/** Renders post Markdown to HTML with raw HTML removed. */
export function renderMarkdown(body: string): string {
  return md.parse(body, { async: false }) as string;
}

/** JSON for an inline <script type="application/ld+json">: "<" is escaped so no value can close the tag. */
export function jsonLd(value: unknown): string {
  return JSON.stringify(value).replace(/</g, "\\u003c");
}

export const TOPICS = {
  discretion: { name: "Discretion", blurb: "Who sees you, where, and when. Decided by you, enforced on every screen." },
  security: { name: "Sign-in and security", blurb: "Only you can open your account, and you can see everything that happens to it." },
  verification: { name: "Verification", blurb: "Every member is an identity-checked adult. Here's what that means and what it doesn't." },
  connections: { name: "Meeting people", blurb: "Fewer, better introductions, and nobody left wondering." },
  safety: { name: "Meet safety", blurb: "Tools for the evening itself, from the door to getting home." },
  data: { name: "Your data", blurb: "What we keep, what we can't read, and how you leave without a trace." },
  membership: { name: "Membership", blurb: "What's free, what isn't, and how to stop paying in one step." },
} as const;
export type Topic = keyof typeof TOPICS;

export type Post = {
  slug: string;
  title: string;
  description: string; // meta description, 70–160 characters
  date: string; // YYYY-MM-DD
  updated?: string; // YYYY-MM-DD, when the feature or the post last changed (optional)
  topic: Topic;
  usp: string; // the one line that sells it
  status: "live" | "coming";
  order: number;
  html: string;
  words: number;
};

const DIR = join(process.cwd(), "content", "posts");

function frontMatter(src: string): { data: Record<string, string>; body: string } {
  const m = /^---\n([\s\S]*?)\n---\n([\s\S]*)$/.exec(src);
  if (!m) throw new Error("missing front matter");
  const data: Record<string, string> = {};
  for (const line of m[1].split("\n")) {
    const i = line.indexOf(":");
    if (i > 0) data[line.slice(0, i).trim()] = line.slice(i + 1).trim().replace(/^"(.*)"$/, "$1");
  }
  return { data, body: m[2] };
}

export function parsePost(slug: string, src: string): Post {
  const { data, body } = frontMatter(src);
  for (const k of ["title", "description", "date", "topic", "usp", "status", "order"]) {
    if (!data[k]) throw new Error(`${slug}: front matter needs ${k}`);
  }
  if (!(data.topic in TOPICS)) throw new Error(`${slug}: unknown topic ${data.topic}`);
  if (data.status !== "live" && data.status !== "coming") throw new Error(`${slug}: status is live or coming`);
  if (data.updated && (!/^\d{4}-\d{2}-\d{2}$/.test(data.updated) || data.updated < data.date)) {
    throw new Error(`${slug}: updated is a YYYY-MM-DD date on or after date`);
  }
  return {
    slug,
    title: data.title,
    description: data.description,
    date: data.date,
    ...(data.updated ? { updated: data.updated } : {}),
    topic: data.topic as Topic,
    usp: data.usp,
    status: data.status,
    order: Number(data.order),
    html: renderMarkdown(body),
    words: body.split(/\s+/).filter(Boolean).length,
  };
}

let cache: Post[] | null = null;

export function allPosts(): Post[] {
  if (!cache) {
    cache = readdirSync(DIR)
      .filter((f) => f.endsWith(".md"))
      .map((f) => parsePost(f.replace(/\.md$/, ""), readFileSync(join(DIR, f), "utf8")))
      .sort((a, b) => a.order - b.order);
  }
  return cache;
}

export function rawPost(slug: string): string {
  return readFileSync(join(DIR, `${slug}.md`), "utf8");
}

export const getPost = (slug: string) => allPosts().find((p) => p.slug === slug);
export const byTopic = (t: Topic) => allPosts().filter((p) => p.topic === t);

/** Up to three other posts: same topic first, then neighbours in reading order. */
export function related(p: Post): Post[] {
  const rest = allPosts().filter((x) => x.slug !== p.slug);
  const same = rest.filter((x) => x.topic === p.topic);
  const near = rest.filter((x) => x.topic !== p.topic).sort((a, b) => Math.abs(a.order - p.order) - Math.abs(b.order - p.order));
  return [...same, ...near].slice(0, 3);
}

export const minutes = (p: Post) => Math.max(1, Math.round(p.words / 220));

/** The date a post last changed: its update date if it has one, else its publication date. */
export const lastChanged = (p: Post) => p.updated ?? p.date;

/** Posts newest-changed first. */
export const recentlyChanged = (n: number) =>
  [...allPosts()].filter((p) => p.status === "live").sort((a, b) => lastChanged(b).localeCompare(lastChanged(a)) || b.date.localeCompare(a.date) || a.order - b.order).slice(0, n);

/** "30 December 2026" */
export const longDate = (d: string) =>
  new Date(d + "T12:00:00Z").toLocaleDateString("en-GB", { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });
