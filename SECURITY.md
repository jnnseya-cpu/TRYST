# Security policy

TRYST holds information about people's private lives. We take reports seriously and we
won't take legal action against good-faith research that follows this policy.

## Reporting a vulnerability

Report privately through GitHub: **Security → Report a vulnerability**
(https://github.com/jnnseya-cpu/TRYST/security/advisories/new). Please don't open a public
issue, and don't post details anywhere until we've fixed it.

Include what you found, how to reproduce it and what an attacker could do with it.

| What we do | When |
|---|---|
| Acknowledge your report | Within 2 working days |
| Tell you whether we accept it and how severe we think it is | Within 7 days |
| Fix critical and high findings | As fast as we can; target 7 days for critical, 30 for high |
| Credit you (if you want) when the fix is published | On release |

## Rules for testing

- Use only accounts you created. Never access, change or delete anyone else's data, and stop
  as soon as you see data that isn't yours.
- No denial of service, spam, social engineering of staff or members, or physical attacks.
- Don't test the identity-provider, payment, email or alarm-centre services themselves; they
  belong to other companies.
- Keep what you learn confidential until we've released a fix.

## In scope

The member app, the staff console (sign-in bypass only; staff accounts are not available),
the public site and this repository's code and build pipeline.

## How we look for problems ourselves (D-75)

Every push runs tests, static analysis (staticcheck, gosec), dependency audits (govulncheck,
npm audit, pip-audit, cargo audit), secret scanning of the full history (Gitleaks), code
scanning (CodeQL) and fuzzing of the parsers that face the outside. The same checks run every
night against the newest advisories; a failure opens a GitHub issue automatically.
Dependabot opens a pull request for every vulnerable or outdated dependency. A person reviews
and merges every fix, and production deploys need a second approval.
