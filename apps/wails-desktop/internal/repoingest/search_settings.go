package repoingest

import "github.com/tigawanna/tangerine/apps/wails-desktop/internal/store"

// The search settings below are shared with CraVfted
// (apps/desktop/internal/embeddings/dims.go) and measured in
// local-rag-evals (SPEC.md). Change them in both apps together.

// Dims is the length of every stored vector. EmbeddingGemma is trained
// Matryoshka-style: the first 256 of its 768 numbers are a usable embedding
// on their own, for a third of the disk and scan time. The model manager
// cuts every vector to Dims, and Dims is part of the model key, so 512 later
// only needs a background re-embed.
const Dims = store.EmbeddingDims

// DocFormat is part of the model key: it names how a repo is written before
// embedding (store.Document, chunked by ChunkDocument). Bump it when that
// format changes, so every repo is embedded again. doc2: the
// "title: … | text: " head on every chunk, not only the first, as in
// CraVfted.
const DocFormat = "+doc2"

// MaxDistance drops semantic hits further than this cosine distance from the
// query (0 same, 1 unrelated). At 256 dims the hits that answer a query sit
// well inside it; it removes the "closest, but about something else" tail
// when nothing matches.
const MaxDistance = 0.45

// RRFK is reciprocal rank fusion's constant: each list adds 1/(RRFK + rank)
// per hit, so a repo both lists found rises to the top.
const RRFK = 60
