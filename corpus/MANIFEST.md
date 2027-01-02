# Corpus Manifest

Curated security knowledge ingested into Third Brain Sec for retrieval over MCP.
Each document carries provenance (`source`, `author`, `license`, `origin`) in its
frontmatter and a visible attribution blockquote in its body. Generated
deterministically by [`tools/build_corpus.py`](tools/build_corpus.py) - do not
hand-edit generated files; re-run the generator.

## Sources

| Source key | Author / project | License | Trust tier | Type | Module(s) |
|---|---|---|---|---|---|
| `payloads4all` | Swissky et al. (PayloadsAllTheThings lineage) | MIT | community | `git_repo` | payloads |
| `hackerone` | HackerOne disclosed reports (public) | public-disclosure | community | `git_repo` | disclosures |
| `ejpt` | eJPT community cheatsheet (INE/eLearnSecurity derived) | unspecified (attribution preserved, private KB use) | community | `internal_wiki` | methodology |
| `profanus` | Effront / profanus-skills-cyber | internal | internal | `internal_wiki` | threat-intel |
| `securitytesting` | SecurityTesting (TheXSSRat / community methodology) | unspecified (attribution preserved, private KB use) | community | `internal_wiki` | checklist |

> **Licensing note.** `payloads4all` is MIT and redistributed with attribution.
> `hackerone` is public vulnerability-disclosure metadata. `ejpt` and
> `securitytesting` carry no explicit licence; they are curated here with
> attribution for private, self-hosted knowledge-base use only - do not
> redistribute them externally without confirming their terms. `profanus` is an
> Effront-internal kit.

## Modules

| Module | Count (at generation) | Retrieval intent |
|---|---|---|
| `payloads` | 44 | Payload and bypass references keyed by CWE |
| `disclosures` | 28 | Top real-world HackerOne reports per bug class |
| `methodology` | 70 | Pentest methodology, enumeration, exploitation, cheatsheets |
| `threat-intel` | 6 | CVE/KEV index, threat catalog, bug-bounty patterns, DoS tooling |
| `checklist` | 13 | Assessment checklists and process notes |

Run `python3 tools/build_corpus.py` then see [`INDEX.md`](INDEX.md) for the full
per-document listing with CWE tags.

## Ingesting

See [`ingest.sh`](ingest.sh). The HackerOne report dataset (`data.csv`, 15k rows)
is ingested through the native CSV path (`thirdbrainctl ingest -csv`) rather than
copied into this corpus, since Third Brain already parses that exact schema
(`program,title,link,upvotes,bounty,vuln_type`).

### Advisories (cvelistV5)

Advisories are **not** part of this Markdown corpus and are **not** shipped in
the repository: the cvelistV5 dataset is multi-GB. They live in the `advisories`
table and are served by `thirdbrain_get_advisory`. A fresh clone of this repo
populates them in one of two ways, both pulling from the upstream
CVE Project dataset: **<https://github.com/CVEProject/cvelistV5>**.

**Option A - online, no local clone (default).** Register the `cvelist` source
and let the worker sync incrementally over the GitHub API:

```bash
thirdbrainctl source register -source-type cvelist \
  -origin-uri https://github.com/CVEProject/cvelistV5 -trust-tier authoritative
./bin/thirdbrain-worker    # syncs advisories, delta-by-commit
```

**Option B - offline bulk seed from a local clone (fast, no API limits).** Clone
the upstream dataset yourself, then import from that path:

```bash
git clone --depth 1 https://github.com/CVEProject/cvelistV5 /path/to/cvelistV5
thirdbrainctl advisory import -dir /path/to/cvelistV5 -concurrency 8
# dry run (parse + count only, no DB writes):
thirdbrainctl advisory import -dir /path/to/cvelistV5 -dry-run -max 5000
```

The `-dir` path is a runtime argument, so it is *your* clone on *your* machine;
nothing is copied into the repo or embedded in the binary. `ingest.sh` runs
Option B automatically when `CVELIST_DIR` is set, and skips it otherwise. Both
options use the same `cvelistV5` parser, so you can bulk-seed once with B and
then keep the store fresh with A.

## Ethical use

This corpus supports authorised security assessment and defensive research only,
consistent with the project `THREAT-MODEL.md` and the README "Ethical Use"
section. It contains no credentials, no target-specific private data, and no
live exploit automation.
