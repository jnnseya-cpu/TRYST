# Security automation (D-75)

What runs by itself, what it does when it finds something, and the GitHub settings only the
owner can switch on.

## What runs

| Check | When | Workflow |
|---|---|---|
| Unit, integration and browser tests; static analysis (staticcheck, gosec); govulncheck | Every push and pull request | `backend.yml`, `frontend.yml`, `integration.yml` |
| Secret scan of the whole history (Gitleaks) | Every push, pull request, nightly | `security.yml` |
| Known vulnerabilities in Go, npm, Python and Rust dependencies | Every push, pull request, nightly | `security.yml` |
| Fuzzing: signed internal calls, the staff roster, the Growth Brief contract, the growth profile, term matching, observation ingest (30 s each on a push, 5 min at night) | Every push, pull request, nightly | `security.yml` |
| Code scanning (CodeQL, security-extended queries) for Go, TypeScript, Python and the workflows | Every push, pull request, weekly | `codeql.yml` |
| Container image scan (Trivy, HIGH and CRITICAL fail the build) | Every push | `integration.yml` |
| Dependency updates and security fixes, as pull requests | When an advisory is published; weekly otherwise | `.github/dependabot.yml` |
| Nothing built changes or disappears unrecorded | Every push | `baseline.yml` |

## When something is found

- **A nightly check fails:** an issue titled *Nightly security checks are failing* (label
  `security`) is opened, or a comment is added to the open one, with a link to the run. Open
  the run, find the failing step, fix it or merge the Dependabot pull request for it, then
  run the workflow again (Actions → security → Run workflow). The issue closes itself on the
  next clean run.
- **A fuzzer finds a crash:** the failing input is attached to the run (`fuzz-crashers`). Copy
  it into the package's `testdata/fuzz/<Target>/` so it stays a regression test, then fix.
- **Dependabot opens a pull request:** wait for CI, read the change log for anything that
  changes behaviour, merge. Production still needs the deploy approval.
- **Someone reports a vulnerability:** it arrives privately under Security → Advisories.
  Acknowledge within 2 working days ([SECURITY.md](../../SECURITY.md)).

## GitHub settings the owner must switch on (once)

These can't be set from code. In the repository on GitHub:

1. **Settings → Code security:** turn on *Dependabot alerts*, *Dependabot security updates*,
   *Secret scanning* with *Push protection*, and *Private vulnerability reporting*.
2. **Settings → Rules → Rulesets → New branch ruleset** for `main` (after H12): require a pull
   request with 1 approval and *Require review from Code Owners*; require these status checks
   (names exactly as GitHub shows them): *Backend (Go)*, *Agents (Python)*, *Crypto core (Rust)*,
   *Web PWA (Next.js)*, *Passkey login end-to-end (Chromium virtual authenticators)*,
   *Container images and infrastructure*, *Spec consistency and migration drift*,
   *OpenAPI and Protobuf contracts*, *Editorial rules, types and static build*,
   *Baseline lock*, *Secret scan (full history)*, *Known vulnerabilities in dependencies*,
   *Fuzz the parsers that face the outside* and the four *Analyze (…)* checks; block force
   pushes and deletions.
3. **Settings → Environments → production:** required reviewer (already expected by `deploy.yml`).
4. **Account:** 2FA with a security key on every GitHub account with write access.
5. **Settings → General → Danger zone:** consider making the repository private. It is public
   today: anyone can read the code, the security design and the launch audit. CodeQL is free
   only for public repositories; a private one needs GitHub Code Security.

## After the D-76 security fixes (owner, once per environment)

These changes are in code but only take effect when applied:

1. **Re-apply Terraform** (`deploy/gcp/terraform`) for staging and production. Google now
   accepts the deploy workflow's token only for repository id `1404468449`, `refs/heads/main`,
   the GitHub environment of the same name and `.github/workflows/deploy.yml` on `main`.
   Until it is applied the old, looser rule stays in force; after it is applied, deploys work
   only once `main` is the default branch (H12) and both GitHub environments exist.
2. **GitHub → Settings → Environments:** create `staging` and `production` (production with a
   required reviewer). The deploy jobs already name them.
3. **Cloud SQL ownership (from a machine on the private network, as the `postgres` user):**
   for each database run `ALTER DATABASE <db> OWNER TO <svc_user>;` and
   `REVOKE cloudsqlsuperuser FROM <svc_user>;` (users: identity_svc, profile_svc, safety_svc,
   commerce_svc, growth_svc, keys_svc, ledger_svc). setup.sh can't reach the private address.
4. **Off-site backup host:** give the backup key a forced command
   (`command="rrsync -wo <backup directory>",restrict` in `authorized_keys`) and pin the host
   key in `/root/.ssh/known_hosts` on the VM instead of accepting it on first use.
5. **Re-run `setup.sh`**, then `fetch-secrets.sh` on the VM: the API now receives the staff
   roster and sign-in settings, which voucher issuing needs (it answered 401 before).
6. **A VPS without the Google load balancer:** set `PUBLISH_ADDR=127.0.0.1` (the default) and
   put the reverse proxy on the same host; `deploy.sh` sets `0.0.0.0` only for the load
   balancer's health checks, which Cloud Armor and the firewall restrict.

## Deliberately not automated

- **Merging fixes and deploying them.** An automatic path from "a bot changed the code" to
  "production runs it" is the most valuable target an attacker could have (a poisoned
  dependency, a hijacked action). People merge, and production needs a second approval.
- **Bots that write code from issue text.** Issue text is attacker-controlled; a code-writing
  bot that reads it can be talked into adding a backdoor. If one is added later, it may only
  open draft pull requests, with no secrets and no write access to anything else.
