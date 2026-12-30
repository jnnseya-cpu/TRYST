---
title: "Behind the app: how we look after TRYST itself"
description: Who at TRYST can see what, why serious decisions need two people, how every change is checked, and how to tell us about a weakness privately.
date: 2026-12-30
topic: security
usp: Staff can't read your messages, serious decisions need two people, and every change to TRYST is checked before it reaches members.
status: live
order: 27
---
The features in this journal protect you from the people you meet and from anyone who picks up your phone. This post is about the rest: the people who run TRYST, and the system underneath.

## Who can see what

- **Your messages:** nobody at TRYST. They're [encrypted on your devices](/blog/end-to-end-encrypted-messages/), and we don't hold the keys. When you report a conversation, our safety team sees only the messages you choose to send with the report.
- **The staff console:** it sits behind the company's own sign-in, which needs a hardware security key. Being an employee isn't enough: only people on the safety team's list can open it, and what each person can do depends on their role. A moderator can't see or change the settings that connect TRYST to its suppliers.
- **Everything staff do is recorded.** Each action goes into a log where every entry is linked to the one before and signed, so an entry that was changed or removed shows up when the log is checked.

## Serious decisions need two people

One person, however senior, can't do the things that matter most alone:

- **Removing someone permanently** needs a second moderator to confirm it.
- **Overturning a permanent removal** on appeal needs two different senior reviewers.
- **Changing where member data goes**, such as the address of a checking service or the mail server, needs a second senior person to switch it on.

[Fair moderation](/blog/report-block-and-fair-moderation/) explains how reports and appeals work from your side.

## How changes to TRYST are checked

Every change to the code runs the full set of automatic tests, checks for known weaknesses in the software TRYST is built on, a search for passwords or keys left in the code, and tests that feed the parts facing the internet with malformed data. The same checks run again every night against newly published weaknesses, and a failure is raised with the team automatically.

A person reviews every change. Nothing reaches the live service without a second approval, and only changes from the main line of work can be released at all.

Underneath, the member databases sit on a private network with no public address, backups are encrypted before they're written, and each part of the system can reach only what it needs.

## Tell us about a weakness

If you find a security problem, please tell us privately. Our policy and the reporting address are published in the standard place for security researchers, `/.well-known/security.txt`. We acknowledge reports within two working days and won't take action against good-faith research that follows the policy.

An independent penetration test by an accredited firm is a condition of launch.

## Why it's different

Privacy features are only as strong as the people and systems behind them. TRYST is built so that no single person, and no single mistake, is enough: messages we can't read, decisions that need a second person, a record of every staff action, and checks on every change before it reaches you.

## What it doesn't do

- No system can be made unbreakable, and we don't claim TRYST is. We aim to make any single failure not enough, and to find problems before anyone else does.
- It can't protect an account from someone who has your unlocked phone and your face. That's what the [emergency lock](/blog/emergency-lock/) and [Burn](/blog/quick-exit-and-burn/) are for.
- Because we can't read your messages, we can't recover them for you either.
- The checking services, payment provider and alarm centre we use run their own systems. We choose them carefully and send them only what each needs, but we don't run their security.

## In short

Your messages stay between your devices. Everything else is watched, recorded and checked by more than one person.
