# ADR-004: Embedding Model Candidates and Selection Framework

**Status:** Deferred
**Date:** 2026-12-14

## Context

TBS requires a multilingual embedding model (PT-BR/EN) for semantic search over security documentation, advisories, and workspace knowledge. The PRD (section 5, ADR-004) mandates:

- Multilingual support (Portuguese and English) as a hard requirement
- Local inference via ONNX Runtime (no external API for private content)
- A model manifesto that fixes: identifier, revision, license, dimension, tokenizer, max_seq_length, pooling, vector normalization, distance metric, and query/document prefixes
- Chunk size derived from the model's max_seq_length (never exceed it; silent truncation prohibited)
- Embeddings with different manifests are never compared

The M0.05 spike defined three candidate models with complete manifests and validated their properties. The final choice is deferred to benchmark stage 1 (M0.08), which will evaluate quality on a PT/EN gold set.

## Decision

Three candidates are documented with complete manifests. The final selection is **deferred** to benchmark stage 1, which varies the 3 models across lexical, exact, and hybrid retrieval modes on a 10k-chunk corpus with the PT/EN gold set. The winning model must meet Recall@8 >= 0.85 and nDCG@8 >= 0.75 on the gold set, within acceptable RAM and throughput constraints.

### Candidate 1: multilingual-e5-small (baseline)

| Property | Value |
|---|---|
| HuggingFace repo | intfloat/multilingual-e5-small |
| License | MIT |
| Dimension | 384 |
| Tokenizer | xlm-roberta |
| max_seq_length | 512 |
| Pooling | mean |
| Normalization | L2 |
| Distance metric | cosine |
| Query prefix | "query: " |
| Document prefix | "passage: " |
| Parameters | 118M |
| Estimated RAM | ~450 MB |
| Storage (500k chunks, float32) | ~0.72 GB raw vectors |

### Candidate 2: multilingual-e5-base

| Property | Value |
|---|---|
| HuggingFace repo | intfloat/multilingual-e5-base |
| License | MIT |
| Dimension | 768 |
| Tokenizer | xlm-roberta |
| max_seq_length | 512 |
| Pooling | mean |
| Normalization | L2 |
| Distance metric | cosine |
| Query prefix | "query: " |
| Document prefix | "passage: " |
| Parameters | 278M |
| Estimated RAM | ~1100 MB |
| Storage (500k chunks, float32) | ~1.43 GB raw vectors |

### Candidate 3: BGE-M3 (highest capacity)

| Property | Value |
|---|---|
| HuggingFace repo | BAAI/bge-m3 |
| License | MIT |
| Dimension | 1024 |
| Tokenizer | xlm-roberta |
| max_seq_length | 8192 |
| Pooling | CLS |
| Normalization | L2 |
| Distance metric | cosine |
| Query prefix | (none) |
| Document prefix | (none) |
| Parameters | 568M |
| Estimated RAM | ~2200 MB |
| Storage (500k chunks, float32) | ~1.91 GB raw vectors |

### Chunk size constraints

All models share a uniform max chunk size of 450 tokens during comparison (keeping evaluation fair), regardless of BGE-M3's 8192 token window. The rule is:

```
max_chunk_tokens = min(model.max_seq_length - 62, 450)
```

The 62-token margin accounts for heading/title prefix. Any chunk exceeding the limit fails the quality check - silent truncation is prohibited.

### Storage estimates (halfvec)

Using pgvector's halfvec (float16), storage is halved:
- 384d: ~0.36 GB for 500k chunks
- 768d: ~0.72 GB for 500k chunks
- 1024d: ~0.95 GB for 500k chunks

Impact on recall from halfvec quantization is pending evaluation in benchmark stage 2.

## Consequences

- **Deferred:** The final model choice depends on benchmark stage 1 results with the PT/EN gold set. All three candidates meet the basic requirements (multilingual, MIT license, ONNX available, cosine distance).
- **Constraint:** All three candidates use xlm-roberta tokenizer, simplifying tokenization infrastructure.
- **Tradeoff:** Smaller models (384d) save storage and RAM but may underperform on recall; larger models (1024d) offer better capacity but require 4-5x the resources.
- **Constraint:** Embeddings from different models/dimensions are never compared. Model change requires full re-embedding (blue/green reindexing).
- **Risk:** BGE-M3's CLS pooling differs from E5's mean pooling. Query/document prefix differences between E5 (requires prefixes) and BGE-M3 (no prefixes) must be handled by the embedding provider interface.

## Evidence

- `experiments/m0/embeddings/model_manifests.json` - complete manifests for all 3 candidates with comparison criteria, chunk size constraints, and storage estimates
- `experiments/m0/embeddings/benchmark_test.go` - 4 validation tests:
  - TestManifestCompleteness - all 3 candidates present with required fields (dimension, max_seq_length, tokenizer, pooling, normalization, distance metric, ONNX availability, license, PT+EN language support)
  - TestManifestPrefixes - correct query/document prefixes per model
  - TestManifestVectorStorageEstimate - storage calculations verified (384d x 500k < 1 GB)
  - TestChunkSizeConstraints - effective chunk size within 250-450 token range for all candidates
