# Baseline changes

Every change to what has been built, with the reason. Written by `scripts/baseline.py --update`; never edit by hand.

## 2026-11-08: First baseline: everything built up to a14b57e (D-01 to D-72, launch audit cycle 1, vendor keys, communications)
1090 locked items. Removed 0, changed 0, added 1090.

## 2026-11-10: Growth intelligence embedded in the platform, invisible to members (D-73): growth-svc, console Growth pages, aggregate-only signals (k >= 50 people), Growth Brief contract, guide pages off by default, deploy wiring; nothing removed
1172 locked items. Removed 0, changed 23, added 82.

**Changed:**

- `build:.github/workflows/integration.yml`
- `build:backend/Dockerfile`
- `build:backend/go.mod`
- `build:deploy/gcp/compose.yml`
- `build:deploy/gcp/deploy.sh`
- `build:deploy/gcp/fetch-secrets.sh`
- `build:deploy/gcp/setup.sh`
- `build:deploy/gcp/terraform/lb.tf`
- `build:deploy/gcp/terraform/network.tf`
- `build:deploy/gcp/terraform/secrets.tf`
- `build:deploy/gcp/terraform/sql.tf`
- `build:deploy/gcp/terraform/variables.tf`
- `build:frontend/Dockerfile`
- `build:frontend/next.config.ts`
- `build:scripts/provision-safety-secrets.sh`
- `build:scripts/test-postgres.sh`
- `doc:docs/runbooks/deploy.md`
- `doc:docs/runbooks/go-live.md`
- `doc:docs/spec/00_README.md`
- `doc:docs/spec/03_Backend.md`
- `doc:docs/spec/06_Decisions_and_Changes.md`
- `doc:docs/spec/09_Operating_System.md`
- `doc:launch-audit/human-actions.md`

**Added:**

- `api:internal.v1.yaml GET /internal/v1/growth/aggregates`
- `api:ops.v1.yaml GET /growth/actions/{id}`
- `api:ops.v1.yaml GET /growth/actions/{id}/export`
- `api:ops.v1.yaml GET /growth/audit`
- `api:ops.v1.yaml GET /growth/briefs/effective`
- `api:ops.v1.yaml GET /growth/briefs/{id}`
- `api:ops.v1.yaml GET /growth/experiments/{id}`
- `api:ops.v1.yaml GET /growth/opportunities`
- `api:ops.v1.yaml GET /growth/overview`
- `api:ops.v1.yaml POST /growth/actions`
- `api:ops.v1.yaml POST /growth/actions/{id}/approve`
- `api:ops.v1.yaml POST /growth/actions/{id}/execute`
- `api:ops.v1.yaml POST /growth/actions/{id}/rollback`
- `api:ops.v1.yaml POST /growth/briefs`
- `api:ops.v1.yaml POST /growth/briefs/{id}/approve`
- `api:ops.v1.yaml POST /growth/briefs/{id}/drafts`
- `api:ops.v1.yaml POST /growth/freeze`
- `api:ops.v1.yaml POST /growth/observations`
- `api:ops.v1.yaml POST /growth/pages`
- `api:ops.v1.yaml POST /growth/refresh`
- `doc:docs/spec/10_Growth_Intelligence.md`
- `growth:backend/internal/growth/profile.tryst.json`
- `growth:shared/contracts/growth/fixtures/negative-audience-too-long.json`
- `growth:shared/contracts/growth/fixtures/negative-duplicate-channel.json`
- `growth:shared/contracts/growth/fixtures/negative-empty-audience.json`
- `growth:shared/contracts/growth/fixtures/negative-extra-field.json`
- `growth:shared/contracts/growth/fixtures/negative-id-with-space.json`
- `growth:shared/contracts/growth/fixtures/negative-lowercase-market.json`
- `growth:shared/contracts/growth/fixtures/negative-missing-brief-id.json`
- `growth:shared/contracts/growth/fixtures/negative-no-evidence.json`
- `growth:shared/contracts/growth/fixtures/negative-non-utc-time.json`
- `growth:shared/contracts/growth/fixtures/negative-policy-version-zero.json`
- `growth:shared/contracts/growth/fixtures/negative-schema-version-2.json`
- `growth:shared/contracts/growth/fixtures/negative-score-over-100.json`
- `growth:shared/contracts/growth/fixtures/negative-unknown-channel.json`
- `growth:shared/contracts/growth/fixtures/positive-spec-s6.json`
- `growth:shared/contracts/growth/growth-brief.v1.schema.yaml`
- `page:frontend/app/ops/growth/briefs/[id]/page.tsx`
- `page:frontend/app/ops/growth/page.tsx`
- `route:GET /guides/sitemap.xml`
- `route:GET /guides/{slug}`
- `route:GET /internal/v1/growth/aggregates`
- `route:GET /ops/v1/growth/actions/{id}`
- `route:GET /ops/v1/growth/actions/{id}/export`
- `route:GET /ops/v1/growth/audit`
- `route:GET /ops/v1/growth/briefs/effective`
- `route:GET /ops/v1/growth/briefs/{id}`
- `route:GET /ops/v1/growth/experiments/{id}`
- `route:GET /ops/v1/growth/opportunities`
- `route:GET /ops/v1/growth/overview`
- `route:POST /guides/{slug}/join`
- `route:POST /ops/v1/growth/actions`
- `route:POST /ops/v1/growth/actions/{id}/approve`
- `route:POST /ops/v1/growth/actions/{id}/execute`
- `route:POST /ops/v1/growth/actions/{id}/rollback`
- `route:POST /ops/v1/growth/briefs`
- `route:POST /ops/v1/growth/briefs/{id}/approve`
- `route:POST /ops/v1/growth/briefs/{id}/drafts`
- `route:POST /ops/v1/growth/freeze`
- `route:POST /ops/v1/growth/observations`
- `route:POST /ops/v1/growth/pages`
- `route:POST /ops/v1/growth/refresh`
- `spec:D-73`
- `test:go:backend/cmd/growth-svc.TestConsoleRoutesRefuseUnauthenticatedCallers`
- `test:go:backend/cmd/growth-svc.TestContractMatchesRoutes`
- `test:go:backend/cmd/growth-svc.TestProductionRefusesMissingConfig`
- `test:go:backend/cmd/growth-svc.TestPublicListenerServesGuidePagesOnly`
- `test:go:backend/cmd/identity-svc.TestGrowthCallerReachesOnlyAggregates`
- `test:go:backend/internal/growth.TestApprovalRulesRolesAndFreeze`
- `test:go:backend/internal/growth.TestBriefContractMatchesTheSchemaAndFixtures`
- `test:go:backend/internal/growth.TestBriefToPublishedPageAndBack`
- `test:go:backend/internal/growth.TestCrashAfterPageWriteIsSettledOnRestart`
- `test:go:backend/internal/growth.TestExpiredBriefStopsAQueuedChange`
- `test:go:backend/internal/growth.TestGuidePagesAreInvisibleUntilAnEditorCreatesThem`
- `test:go:backend/internal/growth.TestIngestReplayAndConflict`
- `test:go:backend/internal/growth.TestInjectedTextCannotPublishAnything`
- `test:go:backend/internal/growth.TestReferenceScoresAreUnrounded`
- `test:go:backend/internal/growth.TestSyndicatedCopiesCountOnceAndStaleCannotActivate`
- `test:go:backend/internal/growth.TestTrystProfileClaimsAreTheAuditedWording`
- `test:go:backend/internal/growthsignals.TestOnlyCompleteWeeksAboveTheCohortFloorLeave`
- `test:go:backend/internal/profilesvc.TestTonightCountsTheCityOnly`
- `test:web:frontend/e2e/growth.spec.ts: growth: staff only, imports and scores, pages exist only when an editor creates them, members see nothing`

## 2026-11-10: CI fixes after the runner moved to Ubuntu 26.04: restore drill tolerates newer pg_restore (transaction_timeout), browser job pinned to ubuntu-24.04, terraform fmt of secrets.tf
1172 locked items. Removed 0, changed 3, added 0.

**Changed:**

- `build:.github/workflows/integration.yml`
- `build:deploy/gcp/terraform/secrets.tf`
- `build:scripts/restore-drill.sh`

## 2026-11-10: Founder decisions: launch without an alarm-receiving centre with the safety line hidden (D-74); journal posts and landing copy describe only what runs; guide pages stay off; staff security keys stay required
1175 locked items. Removed 0, changed 9, added 3.

**Changed:**

- `doc:docs/runbooks/deploy.md`
- `doc:docs/spec/06_Decisions_and_Changes.md`
- `doc:launch-audit/README.md`
- `doc:launch-audit/human-actions.md`
- `post:meet-check-ins-and-duress-pin.md`
- `post:tryst-plus-honest-pricing.md`
- `vendor-key:ARC_API_KEY`
- `vendor-key:ARC_SECRET`
- `vendor-key:ARC_URL`

**Added:**

- `spec:D-74`
- `test:go:backend/internal/profilesvc.TestWithoutAnAlarmCentreTheSafetyLineIsHiddenAndNeverClaimed`
- `test:go:backend/internal/vendors.TestContactAlertingWithoutAnAlarmCentre`

## 2026-11-17: ICO registration C2089949 shown in the Terms (1.1), both footers and the legal pack; Next.js 16.4.2 -> 16.4.6 (GHSA-mfr8-8qww-v76h; builds refused to run)
1175 locked items. Removed 0, changed 4, added 0.

**Changed:**

- `build:frontend/package.json`
- `build:site/package.json`
- `doc:docs/launch/legal-review-pack.md`
- `doc:docs/spec/05_Terms_of_Service_draft.md`

## 2026-12-01: Automated security finding and fixing, hardened pipeline (D-75): security and CodeQL workflows, Dependabot, fuzz tests, actions and tools pinned, least-privilege tokens, SECURITY.md and security.txt, CODEOWNERS; term canonicalisation fixed (found by fuzzing)
1179 locked items. Removed 0, changed 8, added 4.

**Changed:**

- `build:.github/workflows/backend.yml`
- `build:.github/workflows/baseline.yml`
- `build:.github/workflows/deploy.yml`
- `build:.github/workflows/frontend.yml`
- `build:.github/workflows/integration.yml`
- `build:.github/workflows/shared.yml`
- `build:.github/workflows/site.yml`
- `doc:docs/spec/06_Decisions_and_Changes.md`

**Added:**

- `build:.github/workflows/codeql.yml`
- `build:.github/workflows/security.yml`
- `doc:docs/runbooks/security-automation.md`
- `spec:D-75`

## 2026-12-01: Go 1.26.11 for GO-2026-6859 (net/http, found by the new nightly scan); Gitleaks configuration with two reviewed false positives
1179 locked items. Removed 0, changed 1, added 0.

**Changed:**

- `build:backend/go.mod`

## 2026-12-12: D-76 security deep dive: deploy trust narrowed to main/this repo/env/workflow; container and metadata isolation; encrypted streaming backups; Cloud Armor limits; staff console cross-site guard, second-lead rules, MAC'd audit chain, replay-proof internal calls; sign-in, member-data and browser hardening with regression tests
1236 locked items. Removed 0, changed 18, added 57.

**Changed:**

- `build:.github/workflows/deploy.yml`
- `build:deploy/gcp/ci-deploy.sh`
- `build:deploy/gcp/compose.yml`
- `build:deploy/gcp/deploy.sh`
- `build:deploy/gcp/fetch-secrets.sh`
- `build:deploy/gcp/offsite-backup.sh`
- `build:deploy/gcp/setup.sh`
- `build:deploy/gcp/terraform/iam.tf`
- `build:deploy/gcp/terraform/lb.tf`
- `build:deploy/gcp/terraform/variables.tf`
- `build:deploy/gcp/vm-startup.sh`
- `build:frontend/next.config.ts`
- `build:scripts/backup.sh`
- `build:scripts/restore-drill.sh`
- `build:site/vercel.json`
- `doc:docs/runbooks/security-automation.md`
- `doc:docs/spec/06_Decisions_and_Changes.md`
- `post:partner-shield.md`

**Added:**

- `spec:D-76`
- `test:go:backend/internal/commercesvc.TestReversalRecordsDebtAndPartialRefundsAccumulate`
- `test:go:backend/internal/growthsignals.TestWeekKeyIsNeverStored`
- `test:go:backend/internal/identity.TestEmergencyLockCannotBeBlockedByStranger`
- `test:go:backend/internal/identity.TestEndedAndExpiredRecoveriesAreDeleted`
- `test:go:backend/internal/identity.TestEraseRemovesChecksAndRecoveries`
- `test:go:backend/internal/identity.TestFaceCheckWindowOutlastsAttempt`
- `test:go:backend/internal/identity.TestFaceChecksRespectWithdrawnConsent`
- `test:go:backend/internal/identity.TestFlushCannotResurrectErasedAccount`
- `test:go:backend/internal/identity.TestForgedUserHandleCannotLockOut`
- `test:go:backend/internal/identity.TestIdleSessionNotRevivedAfterRestart`
- `test:go:backend/internal/identity.TestPendingStateIsSweptAndCapped`
- `test:go:backend/internal/identity.TestProviderErrorIsNotAFailedSignIn`
- `test:go:backend/internal/identity.TestRecoveryBeginLimitIsPerCaller`
- `test:go:backend/internal/identity.TestRevokingDeviceEndsItsSessions`
- `test:go:backend/internal/identity.TestSessionsRevokedHook`
- `test:go:backend/internal/identity.TestSignUpPhonesUKAndIrelandOnly`
- `test:go:backend/internal/identity.TestWrongEmergencyCodeWritesNothing`
- `test:go:backend/internal/meet.TestRightPINResetsWrongCountBeforeLockout`
- `test:go:backend/internal/meet.TestWrongPINsEscalateAsDuress`
- `test:go:backend/internal/opsguard.TestAllowed`
- `test:go:backend/internal/opsguard.TestRefuseFrom`
- `test:go:backend/internal/profilesvc.TestAccountLimit`
- `test:go:backend/internal/profilesvc.TestAreaAndIntakeChangesAreLimited`
- `test:go:backend/internal/profilesvc.TestCityOnlyShowsCityLevelDistance`
- `test:go:backend/internal/profilesvc.TestCouplePartnerIsHeldToStage0Gates`
- `test:go:backend/internal/profilesvc.TestDeviceKeysNeedStepUpAndNeverEvict`
- `test:go:backend/internal/profilesvc.TestDissolvedPartnerLosesHandshake`
- `test:go:backend/internal/profilesvc.TestEraseKeepsCounterpartSafety`
- `test:go:backend/internal/profilesvc.TestEraseKeepsFrozenThreadUnderHold`
- `test:go:backend/internal/profilesvc.TestFrozenThreadIsHeld`
- `test:go:backend/internal/profilesvc.TestHandshakeKeepsItsVetoMode`
- `test:go:backend/internal/profilesvc.TestHiddenAreaSurvivesAMove`
- `test:go:backend/internal/profilesvc.TestHugeDimensionsRefusedBeforeDecode`
- `test:go:backend/internal/profilesvc.TestPINGuessingEscalatesAsDuress`
- `test:go:backend/internal/profilesvc.TestPanicIsDedupedAndValidated`
- `test:go:backend/internal/profilesvc.TestSafetyRestartNeedsCurrentPIN`
- `test:go:backend/internal/profilesvc.TestSlateIsCappedPerDay`
- `test:go:backend/internal/profilesvc.TestTonightHandlesAreSeparateAndRadiusBound`
- `test:go:backend/internal/profilesvc.TestVendorsGetStrippedBytesAndPseudonym`
- `test:go:backend/internal/safetysvc.TestOpsRefusesCrossSitePosts`
- `test:go:backend/internal/safetysvc.TestSensitiveVendorKeyNeedsSecondLead`
- `test:go:backend/internal/staffauth.TestAccessAndHeaderProxyAreExclusive`
- `test:go:backend/internal/svcauth.TestReplayRefused`
- `test:web:frontend/e2e/messages-hardening.spec.ts: messages: a device key the member hasn't seen is held back until they confirm`
- `test:web:frontend/e2e/messages-hardening.spec.ts: messages: a malformed message from a modified client can't break the conversation`
- `test:web:frontend/test/payload.test.ts: accepts well-formed text and meet payloads`
- `test:web:frontend/test/payload.test.ts: lists every readable string for the safety check`
- `test:web:frontend/test/payload.test.ts: rejects anything a modified client could use to break rendering`
- `test:web:frontend/test/pins.test.ts: does not flag removals`
- `test:web:frontend/test/pins.test.ts: flags an added device and a replaced key until acknowledged`
- `test:web:frontend/test/pins.test.ts: pins silently on first use, including before the other member has a device`
- `test:web:frontend/test/quickExit.test.ts: ends the server session with a keepalive request before leaving`
- `test:web:frontend/test/quickExit.test.ts: skips the logout call when signed out, and still leaves if fetch throws`
- `test:web:site/test/render.test.ts: drops raw block and inline HTML`
- `test:web:site/test/render.test.ts: escapes < in JSON-LD`
- `test:web:site/test/render.test.ts: keeps ordinary Markdown and escapes text`

## 2026-12-12: Go toolchain 1.26.12 for GO-2026-7051 and GO-2026-7052 (net/http)
1236 locked items. Removed 0, changed 1, added 0.

**Changed:**

- `build:backend/go.mod`

## 2026-12-30: Public information refresh after D-76: 14 feature posts updated, new 'Behind the app' post, home and landing amplified, search/social metadata, updated dates, SECURITY.md
1237 locked items. Removed 0, changed 15, added 1.

**Changed:**

- `build:scripts/backup.sh`
- `post:account-recovery-without-a-back-door.md`
- `post:couples.md`
- `post:daily-introductions.md`
- `post:download-or-delete-for-good.md`
- `post:emergency-lock.md`
- `post:end-to-end-encrypted-messages.md`
- `post:hidden-areas.md`
- `post:meet-check-ins-and-duress-pin.md`
- `post:photos-on-your-terms.md`
- `post:quick-exit-and-burn.md`
- `post:report-block-and-fair-moderation.md`
- `post:step-up-and-your-devices.md`
- `post:tonight.md`
- `post:two-checks-every-sign-in.md`

**Added:**

- `post:how-we-look-after-your-account.md`

## 2026-12-30: Privacy: area history (14 d) and daily introductions list (until day end) in the 02 §7 retention table and the legal pack; hourly sweep enforces both; both in the data export
1238 locked items. Removed 0, changed 2, added 1.

**Changed:**

- `doc:docs/launch/legal-review-pack.md`
- `doc:docs/spec/02_Shared_Contracts.md`

**Added:**

- `test:go:backend/internal/profilesvc.TestRetentionSweepDeletesAreaHistoryAndOldLists`

## 2026-12-30: Privacy notice draft v0.1 for counsel (docs/launch/privacy-notice-draft.md); legal pack points to it; journal: removed untrue phone-number sign-up line (sign-up is by email at launch, D-67)
1239 locked items. Removed 0, changed 2, added 1.

**Changed:**

- `doc:docs/launch/legal-review-pack.md`
- `post:two-checks-every-sign-in.md`

**Added:**

- `doc:docs/launch/privacy-notice-draft.md`

## 2026-12-30: Patch new advisories: vite GHSA-p4f5-76q4-ffq7 and semver GHSA-rfgr-cjwv-66j6 (npm audit fix, site and frontend lockfiles); web image upgrades Alpine packages (busybox CVE-2026-124747)
1239 locked items. Removed 0, changed 1, added 0.

**Changed:**

- `build:frontend/Dockerfile`
