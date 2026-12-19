package repoingest

import (
	"slices"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/store"
)

// withinDistance keeps the semantic hits no further than maxDistance from
// the query. Similarity is 1 - cosine distance, so the test is on that.
func withinDistance(hits []store.SearchedRepo, maxDistance float64) []store.SearchedRepo {
	// DeleteFunc filters in place: it reuses hits' backing array.
	return slices.DeleteFunc(hits, func(hit store.SearchedRepo) bool {
		return hit.Match == store.SearchMatchSemantic && hit.Similarity < 1-maxDistance
	})
}

// fuseSearch merges semantic and all-words text hits by reciprocal rank
// fusion, as CraVfted's palette does (global-search/hybrid-rank.ts): each
// list adds 1/(RRFK + rank) per hit, so a repo both found rises to the top
// without comparing cosine with bm25. Semantic goes first, so a tie keeps
// the semantic order. A repo both found keeps its semantic entry, which
// carries the similarity the UI shows.
func fuseSearch(semantic, words []store.SearchedRepo, limit int) []store.SearchedRepo {
	type scored struct {
		hit   store.SearchedRepo
		score float64
		order int // first-seen position, the tie-break
	}
	byID := map[int64]*scored{}
	var all []*scored
	add := func(hits []store.SearchedRepo) {
		for rank, hit := range hits {
			score := 1 / float64(RRFK+rank+1)
			if existing, ok := byID[hit.Repo.ID]; ok {
				existing.score += score
				continue
			}
			entry := &scored{hit: hit, score: score, order: len(all)}
			byID[hit.Repo.ID] = entry
			all = append(all, entry)
		}
	}
	add(semantic)
	add(words)
	slices.SortStableFunc(all, func(a, b *scored) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		}
		return a.order - b.order
	})
	out := make([]store.SearchedRepo, 0, min(limit, len(all)))
	for _, entry := range all[:min(limit, len(all))] {
		out = append(out, entry.hit)
	}
	return out
}
