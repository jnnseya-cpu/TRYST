import { allPosts, jsonLd, lastChanged, longDate, recentlyChanged, TOPICS, type Topic } from "@/lib/posts";
import { ICO_REGISTRATION, SITE_NAME, SITE_URL, TAGLINE } from "@/lib/site";
import { JoinButton } from "@/components/JoinButton";
import { PostCard } from "@/components/PostCard";

export default function Home() {
  const posts = allPosts();
  const recent = recentlyChanged(4);
  const ld = [
    {
      "@context": "https://schema.org",
      "@type": "Organization",
      name: SITE_NAME,
      url: SITE_URL,
      logo: `${SITE_URL}/brand/tryst-logo-512.png`,
      slogan: TAGLINE,
      areaServed: "GB",
      identifier: { "@type": "PropertyValue", propertyID: "ICO registration", value: ICO_REGISTRATION },
    },
    { "@context": "https://schema.org", "@type": "WebSite", name: `${SITE_NAME} journal`, url: `${SITE_URL}/`, inLanguage: "en-GB" },
  ];
  return (
    <>
      <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: jsonLd(ld) }} />
      <section className="hero">
        <p className="eyebrow">The TRYST journal</p>
        <h1>{TAGLINE}</h1>
        <p className="lede">A members&rsquo; club for discreet introductions between identity-checked adults in the UK. Every feature is explained here plainly: what it does, what makes it different, and what it can&rsquo;t do. No hype, no promises we can&rsquo;t keep.</p>
        <ul className="hero-points" aria-label="At a glance">
          <li>Every member passes a live face check and age assurance</li>
          <li>Two checks at every sign-in, and messages only your devices can read</li>
          <li>Verified membership is free; no adverts, no trackers</li>
        </ul>
        <JoinButton label="Join free" />
      </section>

      <section aria-labelledby="new-h" className="topic">
        <div className="topic-head">
          <h2 id="new-h">Recently updated</h2>
          <p>Features change; so do these pages, the same day.</p>
        </div>
        <ul className="recent">
          {recent.map((p) => (
            <li key={p.slug}>
              <a href={`/blog/${p.slug}/`}><strong>{p.title}</strong></a>
              <span> · <time dateTime={lastChanged(p)}>{longDate(lastChanged(p))}</time></span>
            </li>
          ))}
        </ul>
      </section>

      <section aria-labelledby="why-h" className="usp-grid-wrap">
        <h2 id="why-h">Why TRYST, in one line each</h2>
        <ul className="usp-grid">
          {posts.filter((p) => p.status === "live").map((p) => (
            <li key={p.slug}><a href={`/blog/${p.slug}/`}><strong>{p.title}</strong><span>{p.usp}</span></a></li>
          ))}
        </ul>
      </section>

      {(Object.keys(TOPICS) as Topic[]).map((t) => {
        const list = posts.filter((p) => p.topic === t);
        if (list.length === 0) return null;
        return (
          <section key={t} className="topic" aria-labelledby={`t-${t}`}>
            <div className="topic-head">
              <h2 id={`t-${t}`}><a href={`/topics/${t}/`}>{TOPICS[t].name}</a></h2>
              <p>{TOPICS[t].blurb}</p>
            </div>
            <ul className="cards">{list.map((p) => <PostCard key={p.slug} p={p} />)}</ul>
          </section>
        );
      })}
    </>
  );
}
