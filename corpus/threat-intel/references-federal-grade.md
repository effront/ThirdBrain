---
id: "threat-intel/references-federal-grade"
title: "Threat intel: Federal Grade"
module: "threat-intel"
tags: ["threat-intel", "references-federal-grade"]
source: "profanus"
author: "Effront / profanus-skills-cyber"
license: "internal"
origin: "local:profanus-skills-cyber"
---

> **Source:** Effront / profanus-skills-cyber | **License:** internal | **Origin:** local:profanus-skills-cyber
> Curated into the Third Brain Sec corpus for authorised security research.

# Federal-grade controls — what a "state-level" review actually checks

The bar is not "has MFA". A federal-grade SaaS posture is a short list of controls with a
*proof* each. This sheet is the checklist the entry skill scores (0–10) and the evidence to
collect for every one. Aligned with CISA BOD 26-04 (risk-based patch tiers: 3 / 14 / 60 days — 3 days
for the top tier: KEV + exposed + auto-exploitable + total control), NIST SP 800-63B (identity), 800-207 (zero trust), 800-53 (access control), 800-40
(vuln management), and OWASP ASVS 5.0 / API Top 10 2023.

## Identity & access (NIST 800-63B / 800-207)

| Control | The bar | Proof |
|---|---|---|
| IdP MFA on every admin + customer account | phishing-resistant (passkey/WebAuthn) preferred; TOTP minimum | configure + show policy; test a login gets a factor |
| Session binding / short lifetime | access ≤ 15 min, refresh rotation + reuse detection, server-side revocation | replay old cookie after logout → 401 |
| Step-up for sensitive actions | fresh factor before email change / payout / new MFA method | old cookie cannot change email without re-auth |
| Break-glass | a way in that doesn't depend on the IdP/SSO | documented + tested locally |
| Account lifecycle | departed users disabled within 24h; service accounts owned | list + last-used dates |
| No shared/local accounts | one identity per human; no `admin/admin` | user table review |

## Access control / multi-tenancy (800-53 AC / API1–API6)

| Control | The bar | Proof |
|---|---|---|
| Every object has an ownership check at the handler | not only in middleware/UI | token A + id B → 403 |
| RLS on the DB, app role has NOBYPASSRLS | a query can't see another tenant's rows | `select current_user` + `pg_class.relrowsecurity` |
| Role changes invalidate live sessions | bump session version on role/email change | old cookie can't use the new role |
| API keys are per-tenant, scoped, rotatable | not shared org-wide | list keys, scopes, last used |
| Admin surface on an allowlist / separate host | 404 to the world | non-allowlisted IP sees 404 |
| SSRF/egress: the user URL is never trusted | resolve first, validate the resolved IP, block `169.254.169.254` and private/link-local ranges, no blind redirect follow; IMDSv2 enforced | webhook/prefetch pointing at `169.254.169.254` → rejected; skill `ssrf-cloud-metadata` |
| XSS/CSP: strict CSP + Trusted Types | per-response nonce + `strict-dynamic`, no `unsafe-inline`; Trusted Types + DOMPurify; escape by context | `curl -sI "$APP_URL"` shows nonce + `require-trusted-types-for`; skill `xss-csp-trusted-types` |
| Uploaded content is inert | serve from an isolated cookie-less domain; `X-Content-Type-Options: nosniff`; `Content-Disposition: attachment` for SVG/HTML; magic bytes + re-encode; decompression limits | `curl -sI "$APP_URL/uploads/x.svg"` shows nosniff + attachment; skill `file-upload-parsing` |

## Money, webhook & OAuth (800-53 AC- / ASVS V2, V4, V8)

| Control key | The bar | Proof |
|---|---|---|
| `money_idempotency_atomic` | idempotency key written in the same transaction as the effect, unique `(key, scope)`; money in integer minor units | **20 concurrent requests on the same `Idempotency-Key` → exactly 1 effect, 1 row in the effects table** (2 rows = race, critical) |
| `webhook_hmac_antireplay` | HMAC computed over the **raw bytes** (before JSON parse), constant-time compare; timestamp window; unique `(provider, event_id)` in the same tx | tampered body → 400; replayed `event_id` → 200 but one effect; no signature → 400 |
| `oauth_least_scope_per_tenant` | the least scope the integration needs, per tenant; refresh token rotated and stored per tenant; `state`, PKCE, `aud` and `iss` verified; token never shared org-wide | tenant A's token calling tenant B's resource → 403; consent screen shows the minimal scope; replayed/stale refresh token → rejected |

Money is a control, not a feature: a double-grant or a forged webhook is data loss with an audit
trail. Score it with the same rule as everything else — the command output or it does not exist.

## Session & token (NIST 800-63B §7)

| Control | The bar | Proof |
|---|---|---|
| Cookie | `__Host-`, `HttpOnly`, `Secure`, `SameSite=Lax`, no parent Domain | `session_cookie_audit.py` |
| Logout revokes server-side | cookie dead immediately | replay → 401 |
| Password/reset/MFA change revokes sessions | not just the password | replay old cookie → 401 |
| JWT verified fully | signature, `aud`, `iss`, expiry, nonce; no alg=none | forge a token → rejected |
| Tokens in URLs | none | grep logs/referrers for `?token=` |
| Short-lived secrets | ≤ 15 min access / ≤ 30 days refresh | inspect `exp` |

## Edge / network (zero trust, 800-207)

| Control | The bar | Proof |
|---|---|---|
| Origin not exposed | app binds loopback; only proxy/CDN reaches it | `ss -tlnp`; origin IP not reachable |
| Trusted proxy headers normalized | one proxy overwrites `X-Real-IP`/XFF; deny `X-Original-URL`/`Host` spoof | probe header spoof behind proxy |
| TLS | HSTS preload, TLS 1.2+, no weak ciphers, CAA | `testssl.sh`, `records` |
| DNS | registrar lock + MFA, DNSSEC, CAA, SPF/DKIM/DMARC, monitoring | `dig`, registrar console |
| Rate limit by ASN/JA4 + per IP | botnet of 50k IPs can't buy budget | edge config + load test |
| Pre-auth RCE surface | KEV criticals patched in 72h; native decoders guarded (Brotli → 415) | version + KEV query |
| WAF strips bypass headers | `x-middleware-subrequest`, `X-Original-URL` removed at edge | curl through edge |

## Secrets & supply chain (800-161 / SSDF)

| Control | The bar | Proof |
|---|---|---|
| No secrets in git history | scanned all history, not just HEAD | gitleaks/trufflehog + rotate what was found |
| CI actions pinned by SHA | mutable tags are a supply-chain vector (CVE-2025-30066) | `ci_secret_audit.sh` |
| `permissions:` least privilege, no fork secrets | `pull_request_target` reviewed | workflow YAML |
| `ignore-scripts` / lockfile / provenance | `npm ci` with scripts off; exact versions | `.npmrc`, lockfile, `npm audit signatures` |
| SBOM + vulnerability scan | syft/trivy/osv-scanner on every artifact | SBOM file + scan report |
| Rotation runbook | any secret rotated in ≤ 30 min | owner + command per secret |
| Cloud secrets only reachable through verified egress | IMDS/IRSA/Workload Identity creds are the crown jewel; a user-controlled URL that reaches `169.254.169.254` turns SSRF into key theft | probe a fetch → metadata blocked; IMDSv2 (hop limit) enforced; skill `ssrf-cloud-metadata` |

## Data, backup, logging (AU / CP / SC)

| Control | The bar | Proof |
|---|---|---|
| Encrypted DB + encrypted backups, off-account | hourly dump + WAL, Object Lock/versioning | restore drill date + RTO/RPO |
| Restore tested | a real restore, not a file existence check | `backup_restore_drill.sh` output |
| PII encrypted at rest, minimal | know every field and where it lives | schema review |
| Audit log off-host, immutable | who did what, retained ≥ 90 days | log shipping test |
| Alerting on identity events | new MFA method, new API key, new admin, unusual ASN | alert fires test |

## Vuln management & response (800-40, BOD 26-04)

| Control | The bar | Proof |
|---|---|---|
| KEV-driven patch cadence | top criticals ≤ 72h, KEV due dates tracked | `kev_version_probe.sh` + queue |
| Pre-auth RCE tested on staging | exploit attempt is a benign probe | probe log |
| Incident playbook | preserved → contained → revoked → rotated → rebuilt → disclosed | doc + last drill date |
| MTTD/MTTC/MTTR measured | from real events | metrics table |
| Password/identity events reviewed | session revoke works, MFA methods enumerated | IR drill |

## Control keys (for the grill and the score)

Every control above has the key printed by `python3 scripts/score.py --level` — **34 controls,
weight total 113**, in segments: identity 30, access 25, money 13, edge 13, supply 12, data 10,
response 10. That output is the source of truth; if this sheet and `--level` disagree, trust
`--level`. `grill-safe-dev` names the key on every roast and every proof; `secure-by-default`
maps each rule to its key. Control with no command output = `na`, and an `na` on a control that
applies is a blocker in the grill.

## How to score (0–10) — used by the entry skill

- **10** — every control above has a current proof, no open KEV critical, restore tested this
  quarter, KEV cadence measured. This is "federal-grade" for a small SaaS.
- **7–9** — identity/session/multi-tenant solid; gaps in backup drill, CI pinning or KEV cadence.
- **4–6** — some controls exist but with no proof, a few obvious passes (cookie flags, HTTPS).
- **0–3** — no session revocation, secrets in repo, admin on public path, no restore drill.

A control counts only when you can show the command output. "We have MFA" is not a control;
"MFA enforced + replay of old cookie after password reset returns 401" is.
