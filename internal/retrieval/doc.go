// Package retrieval implements hybrid search: lexical FTS (three
// regconfig branches), semantic vector search (exact for private
// corpus, HNSW for public), identifier matching, Reciprocal Rank
// Fusion and provenance-preserving result assembly.
package retrieval
