# TRYST privacy notice — draft for counsel

**Status:** draft v0.1, 30 December 2026. Not yet published. Written from the retention table
([02 §7](../spec/02_Shared_Contracts.md#7-retention-and-erasure)), the data model (02 §4), the
compliance envelope ([01 §14.2](../spec/01_Product.md#142-uk-gdpr--dpa-2018)), the Terms draft
([05](../spec/05_Terms_of_Service_draft.md)), the vendor list
([vendor-checklist.md](vendor-checklist.md)) and the code as built at D-76.

**How to read this draft.** Everything outside the boxes is the member-facing text.
`[FILL: …]` marks a fact we don't have yet (company details, named suppliers).
`REVIEW` boxes are questions for counsel and the DPO; they are removed before publication.
The notice must match 02 §7, which is canonical: change both together. It describes only what
is built and switched on; features that aren't on sale are listed as such in section 18.

**Copy rules that apply:** British English, plain words, no promise of safety (01 §15.1), and
member-facing copy never uses the words "AI" or "artificial intelligence" (01 §3.3).

---

## 1. Who we are

TRYST is run by [FILL: SPV NAME] LIMITED, a company registered in England and Wales
(No. [FILL]), registered office [FILL]. We decide how and why your information is used, which
makes us the "controller" under UK data protection law. We are registered with the
Information Commissioner's Office (ICO), registration number **C2089949**.

Our Data Protection Officer: [FILL: name or role], [FILL: email]. Write to them about anything
in this notice.

> **REVIEW** — Confirm the ICO registration is held by the company named here (ToS 1.1). Confirm
> whether a UK representative or EU representative is needed if members in Ireland are
> accepted (Art. 27 EU GDPR).

## 2. The short version

- **We can't read your messages.** They're encrypted on your devices; we hold only scrambled
  copies we have no key for.
- **We keep as little as we can.** No legal name, no full date of birth, no ID images, no face
  data, no network addresses, no exact location except when you press Panic.
- **We never sell your information,** show adverts or put third-party trackers in TRYST.
- **We never tell anyone whether you have an account,** including a partner, family or
  employer, unless the law requires it or someone's life is at risk.
- **Your sex life and what you're looking for** are used only with your explicit consent, which
  you can withdraw at any time.
- **You can download everything** we hold about you, and **delete your account** in under a
  minute, with a signed proof. A few narrow exceptions are explained in section 10.

## 3. What we collect, and where it comes from

### 3.1 From you, when you join and sign in

| Information | What it's for |
|---|---|
| Your email address | Sending your sign-up code and account notices. Stored encrypted, and as a keyed one-way code so we can find your account without reading the address. It can never sign you in. |
| Your passkeys (the public half only) and the type of each device | Signing you in. Your fingerprint or face never leaves your device; we receive only proof that it matched. |
| Sign-in records: when, which checks were used, phone or computer | Showing you your sign-ins, spotting attempts to break in, locking the account after repeated failures. We don't record your network (IP) address with them. |
| Your emergency-lock code (stored only as a one-way code) | Letting you lock your account from any browser if your phone is taken. |

### 3.2 From our verification providers

To check that you're a real adult, and that only you can sign in on a phone, you complete live
face checks and an ID check **at our verification provider, not at TRYST**. The provider sends us:

- pass or fail, and whether you're over 18;
- your birth year and month (never the day);
- your document number, which we turn into a one-way code straight away and never store as it
  is. We use the code to make sure each person has one account and that someone we've removed
  can't rejoin (section 10);
- a reference to the face template the provider keeps for sign-in checks on your phone. TRYST
  never receives or holds your face data.

> **REVIEW** — Face checks are biometric data used for identification (Art. 9(1)). Condition
> relied on: explicit consent (`biometric_login`), with the computer-and-security-key route as
> the alternative that doesn't need it. Confirm this is sufficient given that age assurance is
> also a legal duty under the Online Safety Act, and whether the V1/V2 checks at sign-up need a
> separate basis from sign-in (B2). Name both providers in section 7 once contracted.

### 3.3 Your profile and what you're looking for

| Information | Notes |
|---|---|
| Display name, photos, short bio, age (from your birth year and month) | Shown to members you're introduced to. |
| Who you are, who you're looking for, the kinds of connection you want and your limits | **Special category data** (your sex life and sexual orientation). Used only with your explicit consent (section 5). We keep the earlier versions so you can see what changed, and so changes can be limited to once every 30 days. |
| Your area (a district from our list), or your city only if you choose | Used to introduce you to people nearby. We never ask for or store your exact location for this. |
| **Area history:** the areas you held before, with the date you left each | Kept for 14 days after you leave an area, so anyone who has hidden that area still doesn't see you straight after a move. Then deleted. |
| Your discretion settings: hidden areas, pause, partner shield entries, notification masking, message expiry | Applied on every screen. Partner shield entries are scrambled on your device and keyed with a secret on our side; we can't turn them back into the contact. |

Photos are stored without the hidden details a camera adds (such as location), each under its
own encryption key, and are re-encoded before any checking service sees them.

### 3.4 Meeting people

| Information | Notes |
|---|---|
| **Your daily introductions list:** who was shown to you that day | Kept until the end of that day (UK time zone: UTC), so the list can't be refreshed for more introductions. Then deleted. |
| Intents you send and receive, replies, and the brief each of you sees | The brief is made from what you've both chosen to share. |
| Tonight: that you're free, for how long and how far you'll travel | Ends when your window ends. |
| Passes and blocks | So you aren't shown to each other again. |

### 3.5 Conversations

Messages, photos you send and meet plans are **end-to-end encrypted** on your devices. We
relay and store only scrambled copies we can't read, and delete them when they expire
(section 9). We do see that a conversation exists, between which two accounts, when messages
were sent and how many, because we need that to deliver them.

Your devices hold the keys. We store each device's public key so others can encrypt to it.

On your device, TRYST checks messages for signs of serious harm (for example threats, fraud or
risk to a child). That check runs on your phone or computer; the message isn't sent to us. If
it finds something, we receive only what kind of concern it was, never the message.

### 3.6 Couples

If you link with a partner, we record the link, who confirmed it and when, the veto rule you
agreed, and when you last both reconfirmed. Each partner confirms from their own device.

### 3.7 Meet safety

| Information | Notes |
|---|---|
| A check-in plan: times, your PIN (as a one-way code), and your trusted contact's email address and the name you gave them | Used only for that meet. The meet place is never sent to us. |
| Check-ins, missed check-ins, duress and Panic | Sent to your trusted contact and, where you've switched it on, to our alarm-receiving centre. |
| **Your exact location, only when you press Panic** | Sent to the alarm-receiving centre and emergency services if available. We never collect location at any other time. |

### 3.8 Safety reports and moderation

If you report someone, we receive the category, the messages you choose to send with the report
(decrypted on your device and sent by you), and anything you write. If someone reports you, we
receive the same about you. Our safety team records its decisions, the reasons, appeals, and
who decided. Every staff action is logged.

### 3.9 Payments

Payments are handled by Stripe. We receive a payment reference, what you bought, whether it was
paid or refunded, and the billing email you choose. Your card details go to Stripe only; we never
see or store them. We keep a one-way code of your payment card for the purposes in section 10,
and to limit one card to two accounts (you and a verified partner).

### 3.10 Notifications

If you allow notifications, we store your browser's notification address. Notifications are
masked: they say something happened without saying what or who.

### 3.11 Information other people give us about you

- A member who reports you (section 3.8).
- A partner linking a couple profile (section 3.6).
- A member who adds you to their **partner shield**: we receive only a keyed one-way code of
  your email address or phone number, never the contact itself, and we use it only to stop that
  member and you seeing each other.
- A member who names you as their **trusted contact**: we receive your email address and the
  name they use for you, and use them only to alert you about their meet.

> **REVIEW** — Art. 14 notice to trusted contacts: the first alert email they receive should
> say who we are, why we have their address, and link to this notice. Partner-shield contacts
> can't be notified (we can't read the contact): confirm the Art. 14(5)(b) exemption applies.

## 4. Why we use it, and our lawful bases

| Purpose | Lawful basis (UK GDPR Art. 6) | For special category data (Art. 9) |
|---|---|---|
| Running your account, signing you in, introductions, conversations, couples, meet tools | Contract: providing the service you asked for | Explicit consent (section 5) |
| Verifying you're a real adult; one account per person | Legal obligation (Online Safety Act age assurance) and legitimate interests (keeping fake and duplicate accounts out) | Explicit consent for face checks |
| Finding and acting on harmful behaviour; reports, moderation, appeals; preventing removed members from returning | Legitimate interests (protecting members); legal obligation (Online Safety Act duties) | Substantial public interest: safeguarding of individuals at risk (DPA 2018 Sch. 1 Pt 2 para 18) |
| Hiding you from people in your hidden areas, including after they move (area history); keeping the daily list fixed (daily introductions list) | Legitimate interests (other members' privacy and protecting profiles from harvesting); contract for the daily list | — (neither record contains special category data) |
| Panic and missed check-ins: alerting your contact, the alarm centre and emergency services | Contract; vital interests where someone is at risk | Vital interests, where you can't consent |
| Reporting to the police, the National Crime Agency or a court | Legal obligation | Substantial public interest / legal claims, as applies |
| Payments, refunds, tax records | Contract; legal obligation | — |
| Security of the service (sign-in records, logs, abuse limits) | Legitimate interests | — |
| Improving safety tools from reports, without your name | Consent (optional; section 5) | Explicit consent |
| Weekly statistics of activity by city (section 13) | Legitimate interests (deciding where to grow) | — (counts only, nothing about any person) |

> **REVIEW** — (1) Confirm each basis; the legitimate-interests rows need a written
> assessment (LIA) each, including area history and the daily list (legal-review-pack §3,
> "Privacy notice lines added in D-76"). (2) Confirm the Sch. 1 Pt 2 para 18 condition for ban
> anchors and safety processing (ToS 15.3, Q13). (3) Confirm whether processing of reports that
> reveal the reported person's sex life needs its own condition.

## 5. Your sex life, your face, and your consent

Three things need your explicit consent. Each is asked separately from the Terms, recorded
in a ledger you can see, and can be withdrawn at any time in your account, with the effect shown:

| Consent | What it covers | If you withdraw |
|---|---|---|
| Your profile in discovery | Using what you've told us about your sex life and who you're looking for, and showing you to other members | You leave Tonight and discovery straight away. Your account stays. |
| Face checks | Live face checks at our verification provider, to verify you and to sign you in on a phone | No new face checks run. Sign in on a computer with a security key instead. |
| Help train safety tools (optional) | Using reports you make, without your name, to improve our safety tools | No future use. It never affects how a report is handled. |

Withdrawing doesn't undo what was lawfully done before, and the consent ledger itself is kept
for the life of your account plus the period the law requires, so we can show what you agreed to.

## 6. Automated decisions

Some decisions are made automatically:

- **Who appears in your daily list and in Tonight.** We choose and order introductions by fit
  with what you both said you want, distance and your discretion settings. This doesn't have a
  legal or similarly significant effect on you.
- **Checks on photos and profile text** before anyone sees them. A photo or text that fails is
  refused or sent to a person; it doesn't affect your account on its own.
- **Immediate freezes for the most serious risks.** If a report or an on-device check indicates
  a threat of violence or a risk to a child, the account can be frozen automatically to protect
  people while a person reviews it, within 15 minutes for risks to a child.

**No permanent removal is ever made automatically.** A person decides it, a second person
confirms it, and you can appeal to a different reviewer. Overturning a permanent removal needs
two senior reviewers. You can ask for any decision about you to be reviewed by a person, and
challenge it, from your account.

> **REVIEW** — Confirm the automatic freeze is outside Art. 22(1) because it is temporary and
> always followed by human review, or that Art. 22(2)/(3) safeguards are met (01 §14.2,
> "human review path for suspensions").

## 7. Who we share information with

**Other members** see your profile when you're introduced, the brief, and your messages (which
they decrypt on their own devices). Your trusted contact receives alerts for meets you set up.

**Service providers** who process information for us under contract, only as we instruct:

| Provider | What they do | What they receive | Where |
|---|---|---|---|
| Google Cloud | Hosting, databases, encryption keys | Everything we store, encrypted | London (UK) |
| [FILL: identity provider 1] and [FILL: identity provider 2] | Face and ID checks | Your face and ID images, at their service only | [FILL: UK/EU] |
| [FILL: alarm-receiving centre] | 24-hour safety line, only if you switch it on | The alert fields for a meet: alias, time window, trusted contact, and location if you press Panic | UK |
| Stripe | Payments | Payment reference, billing email, card details (at Stripe only) | [FILL: see section 8] |
| Hostinger | Sending sign-up codes and notices by email; an off-site copy of our encrypted backups | Your email address and the message; backups it can't decrypt | [FILL: UK/EU data centre] |
| Sightengine | Checking photos for nudity and fake images | The re-encoded photo only | [FILL: EU] |
| Microsoft (PhotoDNA) | Matching photos against known child sexual abuse material | A fingerprint of the photo | [FILL: see section 8] |
| Vercel | Hosting our public website (no member data) | Nothing about members | [FILL] |

None of them may use your information for their own purposes or to train their systems.

**Authorities.** We share information with the police, the National Crime Agency, other
emergency services, regulators or a court when the law requires it, or when someone's life is
at risk or they face serious harm (Terms clause 20). We publish how often, in aggregate, in our
transparency report.

**If the business changes hands,** your information would move only under this notice, and
we'd tell you first.

We never sell your information and never share it for advertising.

## 8. Information outside the UK

We host TRYST in London and require our providers to process member information in the UK or
the European Economic Area. Where a provider's group is based elsewhere (for example in the
United States), any transfer is protected by the UK's International Data Transfer Agreement or
the UK Addendum to the EU standard contractual clauses, with a transfer risk assessment, and
special category data isn't sent there.

> **REVIEW** — Confirm Stripe's and Microsoft's processing locations and transfer mechanism,
> and that no Article 9 data reaches a US sub-processor (01 §14.2, "residency"). If members in
> Ireland are accepted, list the UK adequacy decision as the basis for EEA→UK flows.

## 9. How long we keep it

| Information | How long |
|---|---|
| Messages | 30 days, or 7 or 90 if you choose; then deleted from our servers and your devices |
| Photos you send in a conversation | 7 days |
| Profile photos | Until you remove them or delete your account |
| Briefs and handshake records | 30 days |
| Area history | 14 days after you leave each area |
| Daily introductions list | Until the end of that day (UTC) |
| Sign-in records | 90 days |
| Technical logs (errors and service health; no network addresses, no message content) | [FILL: container log retention] |
| Consent ledger | The life of your account, plus [FILL: statutory period] |
| The provider's face reference for sign-in | The life of your account; deleted at the provider when you delete it |
| Safety reports under review, and evidence under a legal hold | Until decided or until the hold ends |
| [FILL] Decided safety cases and moderation decisions | [FILL] |
| Permanent-removal codes (section 10) | Permanently, or until a successful appeal |
| Payment and tax records | [FILL: usually 6 years, for HMRC] |
| Backups | 35 days rolling; your part becomes unreadable the moment you delete your account |

> **REVIEW** — Gaps: retention of decided safety cases and decisions (not yet set in 02 §7),
> payment records, and container logs. Set them in 02 §7 before publication. Note for 02 §7:
> the code stores no IP address with sign-in records and the load balancer's request logs are
> off (`lb.tf`), which is stronger than the "IP truncated" rows; Cloud Armor's per-address
> limits hold addresses only in memory at Google for the rate window.

## 10. Deleting your account

You can delete your account from your account page at any time. It takes under a minute:

1. We destroy the encryption key that protects your information, which makes it permanently
   unreadable, including in our backups.
2. You leave discovery immediately, and your stored information is deleted.
3. We ask our verification provider to delete its face reference.
4. You get a **signed proof** of what was deleted and what was kept, and why.

We can't restore a deleted account.

**What we keep, and why:**

- **If we permanently removed you** because your conduct endangered someone, we keep one-way
  codes made from your ID document, device and payment card, with a category of reason and the
  date, so you can't open a new account. We keep no messages, profile or evidence alongside
  them. If your appeal succeeds, we destroy them. If we didn't remove you, they're deleted with
  everything else. (Terms clause 15.3.)
- **Safety reports still under review** and evidence under a legal hold, until decided.
- **A conversation under a safety hold** is kept until the hold ends.
- **Someone else's meet check-in plan** keeps running if you delete your account during it,
  because it protects them.
- Information we must keep by law, such as payment records.

## 11. Keeping it secure

Your messages are encrypted on your devices and your stored information is encrypted under keys
only TRYST's systems hold. Every sign-in needs two checks. The databases sit on a private network,
staff access needs a hardware security key and is limited by role, serious decisions need two
people, and every staff action is logged. If a breach puts you at risk, we'll tell you and the
ICO as the law requires.

No system can be made unbreakable. We work to make sure no single failure is enough.

## 12. Your rights

You can:

- **get a copy** of your information: download it from your account at any time, including your
  profile, consents, area history, the day's list, intents, conversations (details, not
  messages, which only your devices can read), payments and decisions about you;
- **correct** anything that's wrong;
- **delete** your account and information (section 10);
- **restrict** or **object to** how we use it, including anything we do on the basis of
  legitimate interests;
- **take it with you** in a machine-readable format (the download is one);
- **withdraw consent** at any time (section 5);
- **ask for a person to review** an automated decision (section 6).

Most of these are in your account and happen straight away. For anything else, write to our
Data Protection Officer. We reply within one month. We'll ask you to confirm the request by
signing in, so nobody else can make it in your name.

You can complain to the **Information Commissioner's Office** at ico.org.uk or on 0303 123 1113.
We'd like the chance to put things right first.

> **REVIEW** — Q16: if a partner makes a subject access request, we intend to withhold any
> partner-shield entry under the third-party exemption (DPA 2018 Sch. 2 para 16), because it
> would reveal the member. The notice says we'll never confirm or deny an account to anyone
> else: confirm the wording for responding to a non-member's request.

## 13. Statistics we produce

We count, each week, how many different members used Tonight or sent an intent in each city.
A count is shared inside TRYST only when it's at least 50 people; smaller counts are withheld.
The counts hold nothing about any person, and the temporary codes used to count each member once
a week are discarded when the week ends.

## 14. Children

TRYST is only for adults aged 18 and over. Every member passes age assurance before they can see
anyone. If we find an account belongs to someone under 18, we close it and delete their
information, except what we must report or keep to protect them.

## 15. Cookies and storage on your device

The TRYST app sets no advertising or tracking cookies and uses no analytics trackers. It stores on
your device only what it needs to work: your sign-in session, your device's message keys, the list
of devices each conversation has seen, and your settings. These are strictly necessary, so they
don't need consent. Burn and account deletion wipe them; so does "Sign out and forget this
device".

Our public website sets no cookies and runs no trackers.

## 16. What we never do

- Sell your information, or share it for advertising.
- Read your messages.
- Hold your face data, ID images, legal name, full date of birth or exact location (except Panic).
- Confirm to anyone else whether you have an account, except as the law requires or to save a life.
- Train systems on your messages. (We can't read them.)

## 17. Changes to this notice

If we change this notice in a way that matters, we'll tell you in the app before the change takes
effect. Where a change needs your consent, we'll ask for it.

## 18. Features that aren't available yet

Some features are built but not switched on (ENVOY, DUO, GHOST and Keys). This notice will be
updated, and you'll be told, before any of them starts using your information.

## 19. Contact

Data Protection Officer: [FILL: email]. Post: [FILL: registered office]. General: [FILL: email].

*Version [FILL], effective [FILL].*

---

## Annex for counsel and the DPO (removed before publication)

1. Every `REVIEW` box above.
2. Fill every `[FILL]`: company, DPO, providers, locations, statutory periods.
3. Set retention for decided safety cases and payment records in 02 §7 first; the notice follows.
4. LIAs for each legitimate-interests row (section 4), including area history and the daily list.
5. DPIA (legal-review-pack §1) should be completed alongside; the notice describes its outcome.
6. Art. 14 wording for trusted contacts' first alert email.
7. Confirm that the 02 §7 "behaviour events" and "aftercare" rows describe features not built at
   launch, so they're left out of this notice (section 18 covers them generally).
