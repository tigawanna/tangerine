package repoingest

import (
	"testing"

	"github.com/tigawanna/tangerine/apps/wails-desktop/internal/store"
)

func hit(id int64, match string, similarity float64) store.SearchedRepo {
	return store.SearchedRepo{Repo: store.ListedRepo{ID: id}, Match: match, Similarity: similarity}
}

func ids(hits []store.SearchedRepo) []int64 {
	out := make([]int64, len(hits))
	for i, h := range hits {
		out[i] = h.Repo.ID
	}
	return out
}

func TestFuseSearchRanksBothFirstAndKeepsSemanticEntry(t *testing.T) {
	semantic := []store.SearchedRepo{hit(1, store.SearchMatchSemantic, 0.8), hit(2, store.SearchMatchSemantic, 0.7)}
	words := []store.SearchedRepo{hit(2, store.SearchMatchText, 0), hit(3, store.SearchMatchText, 0)}
	got := fuseSearch(semantic, words, 10)
	if want := []int64{2, 1, 3}; !equal(ids(got), want) {
		t.Fatalf("order = %v, want %v", ids(got), want)
	}
	if got[0].Match != store.SearchMatchSemantic || got[0].Similarity != 0.7 {
		t.Fatalf("repo found by both = %+v, want its semantic entry", got[0])
	}
	if got := fuseSearch(semantic, words, 2); len(got) != 2 {
		t.Fatalf("limit 2 returned %d", len(got))
	}
}

func TestWithinDistanceDropsFarSemanticHitsOnly(t *testing.T) {
	hits := []store.SearchedRepo{
		hit(1, store.SearchMatchSemantic, 0.9),
		hit(2, store.SearchMatchSemantic, 0.4), // distance 0.6
		hit(3, store.SearchMatchText, 0),
	}
	if got, want := ids(withinDistance(hits, 0.45)), []int64{1, 3}; !equal(got, want) {
		t.Fatalf("kept %v, want %v", got, want)
	}
}

func equal(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
