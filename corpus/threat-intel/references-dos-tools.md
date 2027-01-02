---
id: "threat-intel/references-dos-tools"
title: "Threat intel: Dos Tools"
module: "threat-intel"
tags: ["threat-intel", "references-dos-tools"]
source: "profanus"
author: "Effront / profanus-skills-cyber"
license: "internal"
origin: "local:profanus-skills-cyber"
---

> **Source:** Effront / profanus-skills-cyber | **License:** internal | **Origin:** local:profanus-skills-cyber
> Curated into the Third Brain Sec corpus for authorised security research.

# DDoS / DoS tool fingerprints — block the tool AND the flood

The pattern to expect: one residential IP sends an h2bomb flood, two waves minutes apart,
`GET /`, a tool UA such as `h2bomb/<ver>`, every request answered 429 and the account still
classified `human` — because **the UA is not classified as bot** and `rate_limit` is not a ban
event. The tool announced itself and was let in.

## Tool → UA signature (classify as `bot` the moment it matches)

| Tool | UA / signature | Family |
|---|---|---|
| h2bomb (HTTP/2 Bomb, CVE-2026-49975) | `h2bomb/<ver>` | `h2bomb` |
| H2SlowBomb / HPACKloris | `H2SlowBomb`, `hpackloris` | `h2slowbomb` |
| slowloris | `slowloris` (often none — detect via long headers) | `slowloris` |
| SlowHTTPTest | `slowhttptest` | `slowhttptest` |
| GoldenEye | `Mozilla/5.0 (compatible; GoldenEye/...)` | `goldeneye` |
| LOIC / HOIC | `LOIC`, `HOIC` | `loic` |
| XERXES / Torshammer / Ufonet / Pyloris / Ruddy | name in UA or empty | `dos` |
| Hulk | `HULK` | `hulk` |
| wrk / hey / vegeta / ab / boom | `wrk`, `hey`, `vegeta`, `ApacheBench`, `boom` | `bench` |
| curl / wget / python-requests / aiohttp / httpx / go-http / okhttp | (already) | library |

## Detection layers (cheap → expensive)

1. **UA regex** → verdict `bot` (budget 30/min instead of 120) and `bot-sem-sessao` on account
   APIs. Keep `googlebot`/`bingbot` as search (allowed).
2. **Missing browser signals**: a real browser sends `sec-fetch-site`, `accept-language`,
   `sec-ch-ua` and `accept: text/html`. A flood with UA of Chrome but no cookies and no
   signals is a bot (score ≥ 60).
3. **Burst heuristic in the edge bucket** (your rate-limit layer): if the same key exceeds
   `burst.max` in `< burst.window`, mark it hostile automatically (e.g. 1h at 6 req/min).
   Today only honeypot/trap paths usually do that.
4. **Per-ASN / per-JA4 budget**: a botnet of 50k IPs buys a fresh IP budget every request.
   Group by `/16`/ASN when available (edge rule) — free, and the one that beats a distro.
5. **Log rate**: log the *first* N rate-limit hits per IP per minute, not every hit. One flood
   from a single attacker can write tens of thousands of log lines in minutes. Rate-limit the
   logger.
6. **Sink / tarpit** (optional): answer a hostile 429 with a small random delay and a minimal
   body (already `blockedPage` for hostile HTML). Delay costs attacker time, not your CPU.

## Ban the flood (the fix that was missing)

- `rate_limit` is a **ban event when it repeats**: e.g. 20 `rate_limit` events in 60s from the
  same IP/UA → `ban_ip(reason="rate_limit_burst")` → your ban store (configurable: file, KV, DB
  row) → middleware returns 403 for the floor (6h → 12h → 24h → …).
- Ban by **/64** for IPv6 and by **exact IP** for IPv4; keep an allowlist from env
  (`BAN_ALLOWLIST`) so the operator never bans himself.
- Keep `retry-after` and `X-RateLimit-*`, but **do not** expose `tier` unless `EXPOSE_TIER` is on.

## HTTP/2 Bomb (CVE-2026-49975 / HTTP/2 Bomb class) specifically

- It is a **memory** attack: HPACK amplification + flow-control stall makes the server allocate
  and never free (Apache httpd 2.4.17–2.4.67, CVE-2026-49975; also nginx/IIS/Envoy/Pingora
  per the research). It is NOT only a request flood — h2bomb's request phase is just the
  visible part.
- Mitigate: cap streams per connection and header-list size; limit `SETTINGS_INITIAL_WINDOW_SIZE=0`
  abuse; set `keepalive` / `request` timeouts; if behind Cloudflare, the CF edge absorbs most
  of it — do not expose the origin.
- Monitor RSS + swap: 32 GB host held; a 4 GB host must be watched. The alert is `memory > 80%`
  while request rate is low — that is the bomb, not a flood.
- Probe the artifact: `curl -sI -H 'Accept-Encoding: br'` (decoder path) and check the runtime
  version (`node -v`, `httpd -v`, `nginx -v`) against the fix list.

## The rule

A DoS tool you can name is a tool you can block in one regex and one counter. Block the tool
(UA), the behaviour (burst + no signals), the source (ASN) and the cost (log rate). A defense
that only counts requests per IP loses to a botnet; one that counts by tool + ASN + burst wins
against a small one and at least slows the big one.
