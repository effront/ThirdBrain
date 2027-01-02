#!/usr/bin/env bash
#
# ingest.sh - Register corpus sources and ingest the curated corpus into
# Third Brain Sec. Idempotent at the document level (unchanged files are
# skipped by content digest); sources are registered once per run, so pass
# -reuse to skip registration and supply existing source IDs via env.
#
# Prerequisites:
#   - PostgreSQL + pgvector running (deploy/compose/docker-compose.yml)
#   - thirdbrainctl built (go build -o bin/thirdbrainctl ./cmd/thirdbrainctl)
#   - THIRDBRAIN_EMBEDDING_URL set to the embedding sidecar for real vectors
#     (otherwise a mock provider is used and vector search is degraded)
#
# Usage:
#   bash corpus/ingest.sh                 # register sources + ingest everything
#   bash corpus/ingest.sh --dry-run       # list what would be ingested, no DB writes
#   H1_CSV=/path/to/data.csv bash corpus/ingest.sh   # also ingest HackerOne CSV
#
set -euo pipefail

CTL="${CTL:-./bin/thirdbrainctl}"
CORPUS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DRY_RUN=""
[ "${1:-}" = "--dry-run" ] && DRY_RUN="-dry-run"

fail() { echo "ERRO: $*" >&2; exit 1; }

[ -x "$CTL" ] || fail "thirdbrainctl não encontrado em $CTL (rode: go build -o bin/thirdbrainctl ./cmd/thirdbrainctl)"

# register_source <source-type> <origin-uri> <trust-tier> <license> -> echoes the new source UUID
register_source() {
  local stype="$1" uri="$2" trust="$3" lic="${4:-}" out id
  out="$("$CTL" source register -source-type "$stype" -origin-uri "$uri" -trust-tier "$trust" -license "$lic" 2>&1)" \
    || fail "falha ao registrar source $uri: $out"
  id="$(printf '%s\n' "$out" | sed -n 's/.*id=\([0-9a-fA-F-]\{36\}\).*/\1/p' | head -1)"
  [ -n "$id" ] || fail "não consegui extrair o id da source recém-registrada ($uri): $out"
  printf '%s' "$id"
}

# ingest_module <module-dir> <source-id>
ingest_module() {
  local dir="$1" sid="$2"
  [ -d "$CORPUS_DIR/$dir" ] || { echo "aviso: módulo ausente: $dir"; return 0; }
  echo ">> ingerindo módulo '$dir' (source $sid)"
  "$CTL" ingest -source-id "$sid" --ext md $DRY_RUN "$CORPUS_DIR/$dir" \
    || fail "falha ao ingerir módulo $dir"
}

if [ -n "$DRY_RUN" ]; then
  echo "== DRY RUN: nenhuma escrita no banco =="
  # Dry run needs a source-id flag but never touches the DB.
  for m in payloads disclosures methodology threat-intel checklists; do
    [ -d "$CORPUS_DIR/$m" ] && "$CTL" ingest -source-id "00000000-0000-0000-0000-000000000000" --ext md -dry-run "$CORPUS_DIR/$m"
  done
  echo "== dry run concluído =="
  exit 0
fi

echo "== registrando sources =="
SID_PAYLOADS="$(register_source git_repo      "https://github.com/swisskyrepo/PayloadsAllTheThings" community MIT)"
SID_H1="$(register_source       git_repo      "https://github.com/reddelexc/hackerone-reports"      community public-disclosure)"
SID_EJPT="$(register_source     internal_wiki "local:eJPT"                                          community unspecified)"
SID_PROF="$(register_source     internal_wiki "local:profanus-skills-cyber"                         internal internal)"
SID_SECT="$(register_source     internal_wiki "local:SecurityTesting"                               community unspecified)"
echo "   payloads=$SID_PAYLOADS h1=$SID_H1 ejpt=$SID_EJPT profanus=$SID_PROF sectest=$SID_SECT"

echo "== ingerindo módulos =="
ingest_module payloads     "$SID_PAYLOADS"
ingest_module disclosures  "$SID_H1"
ingest_module methodology  "$SID_EJPT"
ingest_module threat-intel "$SID_PROF"
ingest_module checklists   "$SID_SECT"

if [ -n "${H1_CSV:-}" ]; then
  [ -f "$H1_CSV" ] || fail "H1_CSV apontado mas arquivo não existe: $H1_CSV"
  echo "== ingerindo CSV HackerOne ($H1_CSV) =="
  "$CTL" ingest -source-id "$SID_H1" -csv "$H1_CSV" || fail "falha ao ingerir CSV HackerOne"
fi

# Optional: seed the advisory store offline from a local cvelistV5 clone.
# This uses the native cvelist adapter (advisory import), NOT the markdown path.
# The dataset is multi-GB and is NOT shipped with this repo. Get it yourself:
#   git clone --depth 1 https://github.com/CVEProject/cvelistV5 /path/to/cvelistV5
# then: CVELIST_DIR=/path/to/cvelistV5 bash corpus/ingest.sh
# Without CVELIST_DIR this step is skipped; use the online 'cvelist' source +
# worker instead (upstream: https://github.com/CVEProject/cvelistV5).
if [ -n "${CVELIST_DIR:-}" ]; then
  [ -d "$CVELIST_DIR" ] || fail "CVELIST_DIR apontado mas diretório não existe: $CVELIST_DIR"
  echo "== importando advisories do clone cvelistV5 ($CVELIST_DIR) =="
  "$CTL" advisory import -dir "$CVELIST_DIR" -concurrency "${CVELIST_CONCURRENCY:-8}" \
    || fail "falha ao importar advisories do cvelistV5"
fi

echo "RESULTADO: ingestão do corpus concluída com sucesso."
