#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
build_corpus.py - Curation generator for the Third Brain Sec knowledge corpus.

Transforms external security knowledge repositories into frontmatter-normalised
Markdown that the Third Brain ingestion pipeline can consume directly
(`thirdbrainctl ingest --ext md corpus/`). Every generated document carries:

  * YAML frontmatter (id, title, module, severity, cwe_id, cwe_title, tags)
    parsed by internal/ingestion/frontmatter.go, plus provenance keys
    (source, license, author, origin) kept for the human reader.
  * A visible provenance blockquote at the top of the body so attribution and
    licence survive chunking (the frontmatter block itself is stripped before
    chunking/embedding).

The generator never invents content: it copies and wraps source material, so
re-running it is deterministic and auditable. Run from the repository root:

    python3 corpus/tools/build_corpus.py --src /home/bullet/PROJETOS

Override the source root with --src or the TBS_CORPUS_SRC environment variable.
"""
from __future__ import annotations

import argparse
import os
import re
import sys
from dataclasses import dataclass, field
from pathlib import Path

# --------------------------------------------------------------------------- #
# Source registry: one entry per external repository we curate from.
# trust_tier follows the Third Brain source registry convention.
# --------------------------------------------------------------------------- #


@dataclass
class Source:
    key: str
    repo_dir: str
    author: str
    license: str
    origin: str
    trust_tier: str
    source_type: str


SOURCES = {
    "payloads4all": Source(
        key="payloads4all",
        repo_dir="Payloads4All-master",
        author="Swissky and contributors (PayloadsAllTheThings lineage)",
        license="MIT",
        origin="https://github.com/swisskyrepo/PayloadsAllTheThings",
        trust_tier="community",
        source_type="git_repo",
    ),
    "hackerone": Source(
        key="hackerone",
        repo_dir="hackerone-reports",
        author="HackerOne disclosed reports (public)",
        license="public-disclosure",
        origin="https://github.com/reddelexc/hackerone-reports",
        trust_tier="community",
        source_type="git_repo",
    ),
    "ejpt": Source(
        key="ejpt",
        repo_dir="eJPT",
        author="eJPT community cheatsheet (INE/eLearnSecurity derived)",
        license="unspecified (attribution preserved, private KB use)",
        origin="local:eJPT",
        trust_tier="community",
        source_type="internal_wiki",
    ),
    "profanus": Source(
        key="profanus",
        repo_dir="profanus-skills-cyber",
        author="Effront / profanus-skills-cyber",
        license="internal",
        origin="local:profanus-skills-cyber",
        trust_tier="internal",
        source_type="internal_wiki",
    ),
    "securitytesting": Source(
        key="securitytesting",
        repo_dir="SecurityTesting-master",
        author="SecurityTesting (TheXSSRat / community methodology)",
        license="unspecified (attribution preserved, private KB use)",
        origin="local:SecurityTesting-master",
        trust_tier="community",
        source_type="internal_wiki",
    ),
}

# --------------------------------------------------------------------------- #
# CWE mapping for Payloads4All categories and HackerOne bug-type files.
# Best-effort primary weakness per class; used for identifier extraction and
# advisory cross-linking in retrieval.
# --------------------------------------------------------------------------- #

CWE = {
    "Account Takeover": ("CWE-640", "Weak Password Recovery Mechanism", "high"),
    "API Key Leaks": ("CWE-312", "Cleartext Storage of Sensitive Information", "high"),
    "Argument Injection": ("CWE-88", "Argument Injection", "high"),
    "AWS Amazon Bucket S3": ("CWE-284", "Improper Access Control", "high"),
    "Command Injection": ("CWE-78", "OS Command Injection", "critical"),
    "CORS Misconfiguration": ("CWE-942", "Permissive Cross-domain Policy", "medium"),
    "CRLF Injection": ("CWE-93", "CRLF Injection", "medium"),
    "CSRF Injection": ("CWE-352", "Cross-Site Request Forgery", "medium"),
    "CSV Injection": ("CWE-1236", "Formula Injection in CSV", "medium"),
    "CVE Exploits": ("CWE-noinfo", "Known Vulnerability Exploitation", "high"),
    "Dependency Confusion": ("CWE-427", "Uncontrolled Search Path Element", "high"),
    "Directory Traversal": ("CWE-22", "Path Traversal", "high"),
    "DNS Rebinding": ("CWE-350", "Reliance on Reverse DNS for a Security Decision", "medium"),
    "File Inclusion": ("CWE-98", "PHP Remote/Local File Inclusion", "high"),
    "GraphQL Injection": ("CWE-943", "Improper Neutralization in Data Query Logic", "high"),
    "HTTP Parameter Pollution": ("CWE-235", "Improper Handling of Extra Parameters", "medium"),
    "Insecure Deserialization": ("CWE-502", "Deserialization of Untrusted Data", "critical"),
    "Insecure Direct Object References": ("CWE-639", "Authorization Bypass Through User-Controlled Key", "high"),
    "Insecure Management Interface": ("CWE-419", "Unprotected Primary Channel", "high"),
    "Insecure Randomness": ("CWE-330", "Use of Insufficiently Random Values", "medium"),
    "Insecure Source Code Management": ("CWE-527", "Exposure of CVS Repository to Unauthorized Control Sphere", "medium"),
    "Java RMI": ("CWE-502", "Deserialization of Untrusted Data", "high"),
    "JSON Web Token": ("CWE-347", "Improper Verification of Cryptographic Signature", "high"),
    "Kubernetes": ("CWE-284", "Improper Access Control", "high"),
    "LaTeX Injection": ("CWE-94", "Code Injection", "medium"),
    "LDAP Injection": ("CWE-90", "LDAP Injection", "high"),
    "Methodology and Resources": ("CWE-noinfo", "General Methodology", "info"),
    "NoSQL Injection": ("CWE-943", "Improper Neutralization in Data Query Logic", "high"),
    "OAuth Misconfiguration": ("CWE-287", "Improper Authentication", "high"),
    "Open Redirect": ("CWE-601", "Open Redirect", "medium"),
    "Race Condition": ("CWE-362", "Concurrent Execution using Shared Resource", "high"),
    "Request Smuggling": ("CWE-444", "HTTP Request Smuggling", "high"),
    "SAML Injection": ("CWE-347", "Improper Verification of Cryptographic Signature", "high"),
    "Server Side Request Forgery": ("CWE-918", "Server-Side Request Forgery", "high"),
    "Server Side Template Injection": ("CWE-1336", "Server-Side Template Injection", "critical"),
    "SQL Injection": ("CWE-89", "SQL Injection", "critical"),
    "Tabnabbing": ("CWE-1022", "Use of Web Link to Untrusted Target with window.opener", "low"),
    "Type Juggling": ("CWE-697", "Incorrect Comparison", "medium"),
    "Upload Insecure Files": ("CWE-434", "Unrestricted Upload of File with Dangerous Type", "high"),
    "Web Cache Deception": ("CWE-525", "Use of Web Browser Cache Containing Sensitive Information", "medium"),
    "Web Sockets": ("CWE-1385", "Missing Origin Validation in WebSockets", "medium"),
    "XPATH Injection": ("CWE-643", "XPath Injection", "high"),
    "XSLT Injection": ("CWE-91", "XML/XSLT Injection", "high"),
    "XSS Injection": ("CWE-79", "Cross-site Scripting", "high"),
    "XXE Injection": ("CWE-611", "Improper Restriction of XML External Entity Reference", "high"),
}

H1_CWE = {
    "TOPSSRF": ("CWE-918", "Server-Side Request Forgery", "high"),
    "TOPXSS": ("CWE-79", "Cross-site Scripting", "high"),
    "TOPSQLI": ("CWE-89", "SQL Injection", "critical"),
    "TOPIDOR": ("CWE-639", "Authorization Bypass Through User-Controlled Key", "high"),
    "TOPAUTHORIZATION": ("CWE-285", "Improper Authorization", "high"),
    "TOPAUTH": ("CWE-287", "Improper Authentication", "high"),
    "TOPRCE": ("CWE-94", "Code Injection", "critical"),
    "TOPACCOUNTTAKEOVER": ("CWE-640", "Weak Password Recovery Mechanism", "high"),
    "TOPOAUTH": ("CWE-287", "Improper Authentication", "high"),
    "TOPSSTI": ("CWE-1336", "Server-Side Template Injection", "critical"),
    "TOPCSRF": ("CWE-352", "Cross-Site Request Forgery", "medium"),
    "TOPOPENREDIRECT": ("CWE-601", "Open Redirect", "medium"),
    "TOPREQUESTSMUGGLING": ("CWE-444", "HTTP Request Smuggling", "high"),
    "TOPRACECONDITION": ("CWE-362", "Race Condition", "high"),
    "TOPSUBDOMAINTAKEOVER": ("CWE-350", "Reliance on Reverse DNS", "high"),
    "TOPWEBCACHE": ("CWE-525", "Web Cache Deception", "medium"),
    "TOPUPLOAD": ("CWE-434", "Unrestricted File Upload", "high"),
    "TOPGRAPHQL": ("CWE-943", "Improper Neutralization in Data Query Logic", "high"),
    "TOPDOS": ("CWE-400", "Uncontrolled Resource Consumption", "medium"),
    "TOPAPI": ("CWE-284", "Improper Access Control", "high"),
    "TOPXXE": ("CWE-611", "XML External Entity", "high"),
}

SLUG_RE = re.compile(r"[^a-z0-9]+")


def slug(text: str) -> str:
    return SLUG_RE.sub("-", text.lower()).strip("-")


def yaml_escape(value: str) -> str:
    return value.replace("\\", "\\\\").replace('"', '\\"')


@dataclass
class Doc:
    rel_path: str           # path under corpus/, e.g. payloads/ssrf.md
    doc_id: str             # canonical key, e.g. payloads/ssrf
    title: str
    module: str
    body: str
    source: Source
    cwe_id: str = ""
    cwe_title: str = ""
    severity: str = ""
    tags: list = field(default_factory=list)


def render(doc: Doc) -> str:
    fm = ["---"]
    fm.append(f'id: "{yaml_escape(doc.doc_id)}"')
    fm.append(f'title: "{yaml_escape(doc.title)}"')
    fm.append(f'module: "{yaml_escape(doc.module)}"')
    if doc.severity:
        fm.append(f'severity: "{doc.severity}"')
    if doc.cwe_id and doc.cwe_id != "CWE-noinfo":
        fm.append(f'cwe_id: "{doc.cwe_id}"')
        fm.append(f'cwe_title: "{yaml_escape(doc.cwe_title)}"')
    if doc.tags:
        fm.append("tags: [" + ", ".join(f'"{t}"' for t in doc.tags) + "]")
    fm.append(f'source: "{yaml_escape(doc.source.key)}"')
    fm.append(f'author: "{yaml_escape(doc.source.author)}"')
    fm.append(f'license: "{yaml_escape(doc.source.license)}"')
    fm.append(f'origin: "{yaml_escape(doc.source.origin)}"')
    fm.append("---")
    prov = (
        f"> **Source:** {doc.source.author} "
        f"| **License:** {doc.source.license} "
        f"| **Origin:** {doc.source.origin}\n"
        f"> Curated into the Third Brain Sec corpus for authorised security research.\n"
    )
    return "\n".join(fm) + "\n\n" + prov + "\n" + doc.body.strip() + "\n"


IMG_LINE_RE = re.compile(r"^\s*!\[.*\]\(.*\)\s*$")


def strip_images(text: str) -> str:
    return "\n".join(l for l in text.splitlines() if not IMG_LINE_RE.match(l))


# --------------------------------------------------------------------------- #
# Per-source collectors
# --------------------------------------------------------------------------- #


def collect_payloads(src_root: Path) -> list[Doc]:
    s = SOURCES["payloads4all"]
    base = src_root / s.repo_dir
    docs: list[Doc] = []
    for cat, (cwe_id, cwe_title, sev) in CWE.items():
        readme = base / cat / "README.md"
        if not readme.exists():
            continue
        body = strip_images(readme.read_text(encoding="utf-8", errors="replace"))
        sl = slug(cat)
        docs.append(Doc(
            rel_path=f"payloads/{sl}.md",
            doc_id=f"payloads/{sl}",
            title=f"{cat} - Payloads & Bypasses",
            module="payloads",
            body=body,
            source=s,
            cwe_id=cwe_id, cwe_title=cwe_title, severity=sev,
            tags=["payloads", sl],
        ))
    return docs


def collect_hackerone(src_root: Path) -> list[Doc]:
    s = SOURCES["hackerone"]
    base = src_root / s.repo_dir / "docs" / "tops_by_bug_type"
    docs: list[Doc] = []
    if not base.exists():
        return docs
    for f in sorted(base.glob("*.md")):
        stem = f.stem.upper()
        cwe_id, cwe_title, sev = H1_CWE.get(stem, ("CWE-noinfo", "", "info"))
        body = f.read_text(encoding="utf-8", errors="replace")
        sl = slug(stem.replace("TOP", "top-"))
        docs.append(Doc(
            rel_path=f"disclosures/{sl}.md",
            doc_id=f"disclosures/{sl}",
            title=f"Top HackerOne disclosures: {stem.replace('TOP', '')}",
            module="disclosures",
            body=body,
            source=s,
            cwe_id=cwe_id, cwe_title=cwe_title, severity=sev,
            tags=["disclosures", "hackerone", sl],
        ))
    return docs


def collect_tree(src_root: Path, src_key: str, sub_dirs: list[str],
                 module: str, dest: str, title_prefix: str,
                 extra_files: list[str] | None = None) -> list[Doc]:
    s = SOURCES[src_key]
    base = src_root / s.repo_dir
    docs: list[Doc] = []
    seen: set[Path] = set()
    targets: list[Path] = []
    for sd in sub_dirs:
        p = base / sd
        if p.is_dir():
            targets.extend(sorted(p.rglob("*.md")))
        elif p.is_file():
            targets.append(p)
    for name in (extra_files or []):
        p = base / name
        if p.is_file():
            targets.append(p)
    for f in targets:
        if f in seen:
            continue
        seen.add(f)
        rel = f.relative_to(base)
        body = strip_images(f.read_text(encoding="utf-8", errors="replace"))
        if len(body.strip()) < 40:
            continue
        sl = slug(str(rel.with_suffix("")))
        title = f.stem.replace("-", " ").replace("_", " ").strip().title()
        docs.append(Doc(
            rel_path=f"{dest}/{sl}.md",
            doc_id=f"{dest}/{sl}",
            title=f"{title_prefix}{title}",
            module=module,
            body=body,
            source=s,
            tags=[module, sl],
        ))
    return docs


def collect_ejpt(src_root: Path) -> list[Doc]:
    return collect_tree(
        src_root, "ejpt",
        sub_dirs=["assessment-methodologies", "hostnetwork-penetration-testing",
                  "webapp-penetration-testing", "penetration-testing-prerequisites"],
        module="methodology", dest="methodology", title_prefix="eJPT: ",
        extra_files=["ejpt-cheatsheet.md", "ejpt-references.md"],
    )


def collect_profanus(src_root: Path) -> list[Doc]:
    return collect_tree(
        src_root, "profanus",
        sub_dirs=["references"],
        module="threat-intel", dest="threat-intel", title_prefix="Threat intel: ",
    )


def collect_securitytesting(src_root: Path) -> list[Doc]:
    return collect_tree(
        src_root, "securitytesting",
        sub_dirs=["Checklists", "TheBasicsOf", "OSCP", "pentesting"],
        module="checklist", dest="checklists", title_prefix="SecTest: ",
    )


COLLECTORS = [
    collect_payloads, collect_hackerone, collect_ejpt,
    collect_profanus, collect_securitytesting,
]


def build(src_root: Path, out_root: Path) -> list[Doc]:
    all_docs: list[Doc] = []
    for c in COLLECTORS:
        all_docs.extend(c(src_root))
    for d in all_docs:
        dest = out_root / d.rel_path
        dest.parent.mkdir(parents=True, exist_ok=True)
        dest.write_text(render(d), encoding="utf-8")
    write_index(out_root, all_docs)
    return all_docs


def write_index(out_root: Path, docs: list[Doc]) -> None:
    by_module: dict[str, list[Doc]] = {}
    for d in docs:
        by_module.setdefault(d.module, []).append(d)
    lines = ["# Corpus Index", "",
             f"Generated by `corpus/tools/build_corpus.py`. {len(docs)} documents.",
             "", "Do not edit generated files by hand; re-run the generator.", ""]
    for module in sorted(by_module):
        lines.append(f"## {module} ({len(by_module[module])})")
        lines.append("")
        for d in sorted(by_module[module], key=lambda x: x.doc_id):
            cwe = f" `{d.cwe_id}`" if d.cwe_id and d.cwe_id != "CWE-noinfo" else ""
            lines.append(f"- [`{d.doc_id}`]({d.rel_path}) - {d.title}{cwe}")
        lines.append("")
    (out_root / "INDEX.md").write_text("\n".join(lines), encoding="utf-8")


def main() -> int:
    ap = argparse.ArgumentParser(description="Build the Third Brain Sec corpus.")
    ap.add_argument("--src", default=os.environ.get("TBS_CORPUS_SRC", "/home/bullet/PROJETOS"),
                    help="Directory containing the source repositories.")
    ap.add_argument("--out", default=str(Path(__file__).resolve().parents[1]),
                    help="Output corpus directory (default: the corpus/ dir).")
    args = ap.parse_args()
    src_root = Path(args.src)
    out_root = Path(args.out)
    if not src_root.is_dir():
        print(f"error: source root not found: {src_root}", file=sys.stderr)
        return 1
    docs = build(src_root, out_root)
    mods: dict[str, int] = {}
    for d in docs:
        mods[d.module] = mods.get(d.module, 0) + 1
    print(f"generated {len(docs)} documents into {out_root}")
    for m in sorted(mods):
        print(f"  {m}: {mods[m]}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
