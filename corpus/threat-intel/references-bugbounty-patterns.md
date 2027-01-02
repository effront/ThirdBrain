---
id: "threat-intel/references-bugbounty-patterns"
title: "Threat intel: Bugbounty Patterns"
module: "threat-intel"
tags: ["threat-intel", "references-bugbounty-patterns"]
source: "profanus"
author: "Effront / profanus-skills-cyber"
license: "internal"
origin: "local:profanus-skills-cyber"
---

> **Source:** Effront / profanus-skills-cyber | **License:** internal | **Origin:** local:profanus-skills-cyber
> Curated into the Third Brain Sec corpus for authorised security research.

# Bug bounty patterns that pay — the replicable shapes, 2024–2026

Disclosed reports and statistics, distilled to *patterns you can test on your own SaaS today*.
Most are authorization/logic bugs (still the highest-paying, fastest-growing class), not
scanner output.

Statistics that set the bar:
- HackerOne paid ~US$ 81M across ~1,950 programs in 2024–2025; **authorization flaws (IDOR/BAC)
  are the fastest-growing class** while XSS/SQLi decline (HackerOne 9th Hacker-Powered report).
- GitHub paid US$ 967,280 in 2026 (4,100+ submissions, +119% vs 2025), record single bounty
  **US$ 100k** to Wiz for CVE-2026-3854 (git push metadata injection RCE).
- OpenAI raised critical payouts in Nov 2026: up to US$ 30k for a core critical, up to
  US$ 172k with bonuses. Wormhole pays US$ 50k–500k for a critical **with a runnable PoC**.
- Top awards follow **proof**, not report volume: "validate findings and demonstrate impact".

## The 12 patterns (with the test that proves each)

### 1. IDOR / BOLA on a *workflow* endpoint, not just a read
The classic `/reports/1041` swap is table stakes. The paid ones are **mutations**:
`PATCH /reports/1041`, `POST /invoices/1041/refund`, `PUT /users/1041/role`.
```
# same user-A token, user-B object id
curl -s -o /dev/null -w '%{http_code}\n' -X PATCH -H "Authorization: Bearer $TOKEN_A" \
  -H 'Content-Type: application/json' -d '{"status":"closed"}' https://api.target.test/v1/reports/$ID_B
```
UUIDs are not authorization. Check `numeric id`, `uuid`, `slug`, `email`, nested ids and
GraphQL global ids (`node(id:)`).

### 2. IDOR on a *secondary* object (the 5-technique report)
`$20k` for hijacking push-notification subscriptions without logging in (Intigriti, 2026).
Look for objects a page fetches but nobody thinks to swap: push subscription endpoints,
webhook configs, notification preferences, saved filters, draft ids, billing portal sessions,
API-key ids. Test the **unauthenticated** variant too (`POST /push/register` with an arbitrary id).

### 3. Cache deception / poisoning → account takeover
ChatGPT paid for **web cache deception**: a `.css` path appended to a session endpoint made the
CDN cache the authenticated response, and the attacker read the victim's access token/name/email.
Test: `GET /account` vs `GET /account/x.css` vs `/account;.css` vs `/account%2F..%2Fx.css` —
if the CDN caches the private body, it's a leak. Then test poisoning on the same response:
send `X-Forwarded-Host`, `X-Forwarded-Scheme`, `X-Original-URL` and a cache-busting-free
`User-Agent`/`Accept-Encoding` pair; if the response that gets *cached* varies with a header
the CDN does not key on, every visitor after you gets your poisoned copy.

### 4. Password reset / recovery ATO
Weak token validation, token in response, token reuse, host-header token redirect, no expiry.
Check: does the reset token appear in the response body? Is it still valid after use? Does
changing Host in a reset request change the link? Can the token be guessed (numeric, short)?

### 5. OAuth redirect_uri / open redirect → token theft
One open redirect in `redirect_uri` (wildcard subdomain, path-append, `?next=`) leaks the
`code`/token. Chain with loginCSRF. Test every redirect URI the provider allows; look for
`redirect_uri=https://app.com.evil.com`, `redirect_uri=https://app.com@evil.com`,
`redirect_uri=https://app.com/callback/../../x`, and query `next=//evil.com`.

### 6. OIDC / JWT signature not verified
CVE-2026-48558 (SimpleHelp, CVSS 10, KEV): id_token accepted **without verifying the signature**.
Forged claims → technician session. Test: flip `alg` to `none`; take the RS256 public key from
JWKS and use it as the HMAC secret so the server verifies your HS256 token with the "public"
key; drop `aud`/`iss` entirely and see if the token is still accepted; unverified `email`/`sub`,
wrong `nonce`, expired token.

### 7. Session cookie leak via subdomain / XSS / shared domain
Cookie set on `.brand.com` is readable by any subdomain (incl. a takeover'd one). Test cookie
`Domain`, then look for subdomain takeover on a partner/tool subdomain. Also: token in
localStorage, `SameSite=None` without `Secure`, `Max-Age` of weeks.

### 8. SSRF via an "image/thumbnail/webhook/PDF" feature
240px thumbnail → internal services (public reports of 2026); `webhook URL` field; PDF
generator; import-from-URL. Test cloud metadata (`169.254.169.254`), internal hostnames,
`file://`, redirect chains, DNS rebinding. Blind? Use an OAST (`interactsh`).

### 9. Business-logic / money: race, negative quantity, rounding
Coupon stacking in a race (Instacart, Stripe, Reverb), negative quantity in cart (Upserve,
Eternal/Zomato), decimal/rounding overflow (Shipt). Test with two concurrent requests on the
same idempotency key / coupon / credit row; check `-1`, `0.001`, `99999999`.

### 10. Broken admin / forgotten endpoint
An admin API still reachable, an old `/v1/` path without the new middleware, a debug endpoint,
`actuator`, a staging host listed in DNS. Enumerate the version history yourself: every
`/v1/`, `/v2/`, `/beta/`, `/legacy/` path, the OpenAPI/Swagger JSON the app ships, and the
endpoints that only appear in the JS bundle.

### 11. Account takeover by identity-verification bypass
Hardcoded HMAC-SHA256 key in an Android app undid Intercom identity verification (a public
2026 report, first critical Android finding). Test: is a client-side HMAC/key used to sign the
"verified user" claim? Per-app secrets copied into the APK are public by definition.

### 12. Prompt injection / agent surfaces (new in 2026)
LLM features + MCP servers are endpoints: tool parameter injection, `file://` traversal,
broken access control on "forgotten" admin tools. Treat an MCP server like a web app
(Burp Repeater works on it without the AI client).

## How to turn a finding into a paid report

1. **Claim, evidence, impact.** One sentence of what is broken, the exact request that
   proves it, and the consequence in the business's words (account takeover of any user,
   read of any tenant's data, charge of N credits).
2. **Non-destructive PoC.** Read another user's data; don't delete it. Prove mutation on your
   own second account/fixture.
3. **Redact other customers' PII** (black bar). Never paste a live token/cookie unredacted.
4. **Reproducible from the report alone** — commands + responses, no "as seen in the video".
5. **Chains**: a single bug is often triaged low; two bugs chained (redirect + OAuth, IDOR +
   admin role, reset + token leak) is not. Report the chain, not the parts.
6. Compare with the disclosed public reports on the same program to find what is *not* yet
   covered — the duplicate is usually the obvious variant; the paid one is the second order of
   consequences.

## Public sources to mine for new patterns

- HackerOne Hacktivity / disclosed reports (sort by bounty), Bugcrowd CrowdStream.
- Intigriti "Bug Bytes" monthly (the 2026 editions — the patterns above).
- PortSwigger research blog, Assetnote, ProjectDiscovery, Wiz/SentinelOne/Unit 42 advisories
  with a "bug bounty" origin (CVE-2026-3854 is one).
- The public bounty-writeup collections: `devanshbatham/Awesome-Bugbounty-Writeups`,
  `ReddCrow12/documents-BBP` (high-reward survey 2024–2025).
