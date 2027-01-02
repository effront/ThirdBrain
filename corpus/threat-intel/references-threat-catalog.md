---
id: "threat-intel/references-threat-catalog"
title: "Threat intel: Threat Catalog"
module: "threat-intel"
tags: ["threat-intel", "references-threat-catalog"]
source: "profanus"
author: "Effront / profanus-skills-cyber"
license: "internal"
origin: "local:profanus-skills-cyber"
---

> **Source:** Effront / profanus-skills-cyber | **License:** internal | **Origin:** local:profanus-skills-cyber
> Curated into the Third Brain Sec corpus for authorised security research.

# Threat catalog — fast criminal, patient APT, and the state-level SaaS kill chain

## 1. Who attacks, what they want, how much time they have

| Adversary | Goal | Time | Entry | What hurts most |
|---|---|---|---|---|
| IAB / access broker | resell access | hours | stolen credentials, stealer logs, VPN/RDP | the session is already authenticated |
| Ransomware affiliate | encrypt + exfiltrate | days (median ~4 from access to deploy) | buys the IAB's access | backup + infra credentials |
| APT (Sandworm, Lotus Blossom, BlueNoroff, UNC6780/TeamPCP) | persistence, espionage, sabotage | months | supply chain, zero-day, identity | long-term confidentiality + destruction |
| Hacktivist / DDoS-for-hire | availability, reputation | minutes | botnet, HTTP/2 bomb, L7 flood | edge capacity + log/disk |

2026 data: 45% of access sold comes from legitimate compromised credentials and 37% from
remote-access portals (Microsoft DDR 2026 / Intel 471). Corporate access averaged
**US$ 113,275** per listing in 2025 (Rapid7) vs US$ 2,726 in 2024. Median initial-access →
ransomware: **~4 days**. Initial access is a bought commodity, not an exploit.

## 2. Kill chains that actually work (not hypothetical)

1. **Infostealer → session → SaaS** (Snowflake: 165+ orgs, 100M people, **no platform vuln**).
   Old credentials, MFA off, password never rotated. Dominant vector of 2026.
2. **OAuth third party → multi-tenant pivot** (Salesloft-Drift: 700+ orgs from one token).
   No password, no exploit — the integrator's token reaches every customer tenant.
3. **Framework middleware bypass** (CVE-2025-29927 Next.js, KEV 2026-12-16): a header skips
   the middleware that holds the auth check.
4. **CI/CD supply chain** (tj-actions CVE-2025-30066; TeamPCP 2026: 26k repos, Trivy/LiteLLM/
   Checkmarx KICS/axios/TanStack): secrets exfiltrated from the pipeline, then self-propagate.
5. **Pre-auth RCE on the edge appliance** (Ivanti Sentry CVE-2026-10520 CVSS 10, ColdFusion
   CVE-2026-48282 CVSS 10, Brotli/Node2Shell CVE-2026-111497 CVSS 9.8, Vite dev server
   CVE-2026-140097 CVSS 9.8): root before any login; CISA 3-day deadline.
6. **Auth bypass via header/spoofing or unverified tokens** (Trellix HX CVE-2026-107101 Host
   header, CVSS 10; SimpleHelp CVE-2026-48558 OIDC id_token unverified, CVSS 10).
7. **DDoS / HTTP/2 bomb** (CVE-2026-49975 class; h2bomb 2026): memory exhaustion or request
   flood from one host — availability is also a security property.

## 3. MITRE ATT&CK techniques that matter here

- **T1550.004 / T1539** — use session cookie / access token (dominant initial access).
- **T1195.001/.002** — dependencies and third-party software (supply chain).
- **T1552.001/.002/.005** — secrets in files, history, repo; CI credentials.
- **T1078.004** — valid cloud accounts, no exploit.
- **T1098** — add MFA method / ghost user to persist after a password reset.
- **T1562.001** — disable defenses (EDR, logging, MFA policy).
- **T1071.001 / T1572** — HTTPS C2 and DNS tunneling (CAV3RN via Google Apps Script + DNS).
- **T1490 / T1486** — inhibit recovery and encrypt; no off-domain backup = game over.
- **T1498 / T1499** — network / endpoint DoS (the HTTP/2 bomb is T1499).

## 4. What a state actor exploits that a criminal doesn't

- Patience for 30–90 days: an unpatched critical, an untested backup, an old static key.
- The trust chain: your SDK, your CI, your OAuth integrator, your developer's extension.
- Identity: AI/SSO tokens, service accounts without owners, ex-employee accounts.
- Structural: registrar/DNS, BGP, CDN, datacenter, hypervisor, firmware.
- You cannot out-traffic a state on a home uplink; you out-design it (see resilience skill).

## 5. Priority rules

1. If the token is worth more than the password, protect the token (short life, rotation,
   binding, revocation) — `session-token-hijack`.
2. If the framework decides auth in middleware, test the bypass on every release.
3. If CI holds a production secret, CI *is* production.
4. If a backup hasn't been restored in a drill, it doesn't exist.
5. If the edge is an appliance, assume pre-auth RCE and patch KEV criticals in 72h.
6. If a tool announces itself in the UA, classify it as a bot and cap its budget.
