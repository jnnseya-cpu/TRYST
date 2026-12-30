---
title: Messages only the two of you can read
description: Conversations open only after a mutual yes and are encrypted on your device for each of your devices. TRYST's servers hold only ciphertext.
date: 2026-10-22
updated: 2026-12-30
topic: data
usp: TRYST can't read your messages, even if it wanted to or was hacked, because they're encrypted on your phone before they leave it.
status: live
order: 8
---
A conversation on TRYST is between you and one other person. Not us, not a hacker who breaks in, not anyone who gets hold of our database.

## The problem

Most messaging on connection apps is stored in readable form on the company's servers. A breach, a rogue insider or a court order can expose it. For conversations like these, that's an unacceptable risk.

## How it works

- A conversation opens **only after a mutual yes**, through [the handshake](/blog/the-handshake/) or [Tonight](/blog/tonight/).
- Each message is **encrypted on your device**, separately for every device that you and the other person use. Your private keys never leave your devices.
- At most **five devices** can read your messages. Letting a new one in needs [both sign-in checks again](/blog/step-up-and-your-devices/) if you already have a device that can, and you're told when one is added.
- **Each conversation remembers the other person's devices.** If a new one appears, theirs or another of yours, the conversation shows a notice and holds your message until you confirm.
- A message that arrives damaged is shown as "This message couldn't be shown", and the rest of the conversation carries on.
- When every session ends, through [Burn](/blog/quick-exit-and-burn/), the [emergency lock](/blog/emergency-lock/), [recovery](/blog/account-recovery-without-a-back-door/) or deleting your account, your old devices stop being able to read new messages.
- TRYST's servers store and relay **only ciphertext** they can't decrypt.
- You choose how long messages are kept: **7, 30 or 90 days**. The shortest period either of you picks applies, and expired messages are deleted.
- **On-device safety checks** run on your phone, not on our servers: they warn you about common scam patterns, refuse to send messages that read as grooming or child exploitation, and freeze a conversation for review if they detect signs of extortion.
- **Block** closes the conversation for both of you and hides you from each other everywhere. They aren't told why.

## Why it's different

Plenty of services say "secure messaging" and mean "encrypted on the way to our server". TRYST means **end-to-end**: the server is a postbox for sealed envelopes. Combined with short retention and safety checks that run on your device, you get privacy without giving up protection from scams and abuse.

## What it doesn't do

- It can't stop the other person from taking a screenshot or photo of their screen.
- Your messages live on your devices. If you lose all your devices, your message history goes with them.
- The first time a conversation sees a device, it trusts it as it is. The notice covers only devices that appear after that.
- If you report a conversation, you choose which messages to share with our safety team. That's the only way we ever see any of it.

## In short

Sealed envelopes, short memories, and safety checks that never send your words to us.
