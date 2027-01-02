---
id: "threat-intel/references-darkweb-economics"
title: "Threat intel: Darkweb Economics"
module: "threat-intel"
tags: ["threat-intel", "references-darkweb-economics"]
source: "profanus"
author: "Effront / profanus-skills-cyber"
license: "internal"
origin: "local:profanus-skills-cyber"
---

> **Source:** Effront / profanus-skills-cyber | **License:** internal | **Origin:** local:profanus-skills-cyber
> Curated into the Third Brain Sec corpus for authorised security research.

# Dark web economics — what is sold, where, and what it costs (2026)

Numbers carry source + year. Verify before putting a figure in a client report; but the shape
of the market is stable and it drives the threat priorities in this kit.

## The market in one picture

```
infected endpoint (infostealer)
      │  every saved password + browser cookie + autofill + wallet + VPN config
      ▼
stealer log  (one ZIP per machine: ~20–30 saved logins, hundreds of cookies)
      │  0–24h direct sale · 12–48h Telegram · 24–72h Russian Market / 2easy
      ▼
initial access broker (IAB)  →  resale to ransomware affiliate / APT / fraudster
      │  access = cookie / VPN / RDP / SaaS admin / OIDC token
      ▼
lateral → data exfil → extortion (median initial access → ransomware: ~4 days)
```

## Prices (2025–2026)

| Asset | Price | Source |
|---|---|---|
| Corporate access listing (avg, 5 forums) | **US$ 113,275** (was US$ 2,726 in 2024) | Rapid7, Mar 2026 |
| SSO access (Okta / Entra / Google Workspace) | US$ 10k–100k; Entra admin US$ 75k | forum reports 2026 |
| Employee credential via phishing | US$ 1k–5k | 2026 |
| VPN access | US$ 1k–10k | 2026 |
| Access via web vulnerability | US$ 2k–15k | 2026 |
| Session cookie with MFA already passed | **30–50% premium** over the credential | 2026 |
| Stealer log (per machine) | US$ 10–100 | Flawtrack 2026 |
| US card + CVV | US$ 10–40 | Rapid7 2026 |
| Complete US identity profile | from US$ 0.95 | Malwarebytes Jun 2026 |

## Volumes (2025–2026)

- 1.217M infected machines in **August 2026** alone: 133M credential records, 58M distinct
  username/password pairs, **385M cookies** captured (Breachsense Aug 2026).
- 1.176M infected machines in **September 2026**; 166k had a Microsoft 365 password saved;
  69k had an OpenAI credential saved (Breachsense Sep 2026).
- June 2026: a **24-billion-record, 8.3 TB Elasticsearch dump** found publicly exposed — login
  URLs + plaintext passwords + session tokens from infostealer logs & Telegram (Cybernews).
- 2.8 billion unique compromised credential sets observed in 2025 (Bitsight).
- 51.7M infostealer packages processed in 2025 (Constella); 45B+ credentials indexed by
  Breachsense across 2026.
- 2,591 initial-access sales advertised Jul 2025–Jun 2026 across 117 countries (Microsoft DDR
  2026 / Intel 471); 45% from legitimate stolen credentials, 37% from remote-access portals.
- Typical infected machine: **median 19–27 saved logins**; a quarter lose >60 credentials.
- Attributed stealer families Aug 2026: Meta 27.7%, RedLine 25.6%, StealC 24.1%, Vidar 19.1%.

## Where it trades

- Marketplaces: **Russian Market**, Exodus, 2easy, Torzon, Black Ops, STYX, BriansClub.
- Telegram: bulk stealer-log channels; "AI agent / LLM account" bundles (Claude, ChatGPT,
  Gemini, Cursor) with 24/7 support and refunds (Okta threat intel, Sep 2026).
- Leak/broker forums: BreachForums, Raid**Sec** (RaidForums clone), "Enterprise SSO Access"
  threads (ShinyHunters-coordinated).

## Incidents that prove the model (use as teaching cases)

| Incident | Scale | Path |
|---|---|---|
| **Snowflake** (2024–2025) | 165+ orgs, 100M people, no platform vuln | old infostealer creds, MFA disabled, never-rotated passwords |
| **Salesloft-Drift** (2025) | 700+ companies | one OAuth token stolen from an integrator → all tenant Salesforce instances |
| **Vercel** (2026) | customer env vars | Context.ai employee → Roblox-cheat Lumma Stealer → OAuth chain → Vercel |
| **Mercor** (2026) | supply chain | same infostealer-to-OAuth pipeline |
| **tj-actions** (2025) | 23k+ repos | action tags rewritten → secrets printed in Actions logs |
| **TeamPCP** (2026) | 26k repos | Trivy/LiteLLM/Checkmarx KICS/axios/TanStack worm |

## What this means for a SaaS

1. The attacker often never touches your login: it buys **the cookie that already passed MFA**.
   Protect the session (short life, rotation, server-side version, binding) — `session-token-hijack`.
2. One token from a connector/integrator is worth more than 1,000 passwords — `oauth-token-pivot`.
3. A stealer log on any employee laptop can reach your CI and cloud — `ci-cd-secret-exfil`.
4. Your customer's email/domain will appear in stealer logs: if you can match it, you can
   pre-emptively force re-auth; if not, you learn from a password reset that didn't help.
5. **A password reset does not end a stolen session.** Revoke sessions and refresh tokens.
6. A leak is a *timing signal*, not proof: verify by replaying the token before claiming breach.

## Budget frame for "state-level"

- US$ 10: a stealer log → one employee's SaaS cookies.
- US$ 10k–100k: one pre-authenticated SSO/cloud session.
- US$ 100k+: a supply-chain vendor compromise.
- Time budget: patient APT waits 30–90 days for a patch to fail or a backup to remain untested.

Sources to cite: Rapid7 2026 Global Threat Landscape, Microsoft Digital Defense Report 2026
(Intel 471), Breachsense Aug/Sep 2026 infostealer reports, Cybernews June 2026 24B dump,
Okta threat intel Sep 2026, Flawtrack Jun 2026, Bitsight 2025, Stingrai Dark Web Price Index 2026.
