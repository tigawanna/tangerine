package embeddings

import (
	"context"
	"strings"
)

// ChunkDocument splits body into encoder-sized chunks so a long README is
// fully indexed instead of silently cut off at the model's context length,
// and puts prefix ("title: <repo> | text: ") in front of every chunk, so
// each chunk names its repo (as in CraVfted; shared spec in local-rag-evals
// SPEC.md). Chunks share roughly an eighth of a window, so a sentence on a
// boundary is still findable from both sides. If the model cannot prepare
// (not downloaded yet), the text goes back whole: Embed then reports
// ErrEmbedderNotReady and the ingest job is skipped rather than failed.
func (m *EmbeddingGemmaModel) ChunkDocument(ctx context.Context, prefix, body string) []string {
	// mu guards the tokenizer and prepared state for the whole split. Nothing
	// here waits on another lock, so Embed (which takes mu next) can't
	// deadlock with it.
	m.mu.Lock()
	defer m.mu.Unlock()
	if body == "" || m.prepareLocked(ctx) != nil {
		return []string{prefix + body}
	}
	count := func(s string) int { return len(m.tokenizer.EncodeDocument(s)) }
	// Both counts include BOS and EOS, so the budget sits a couple of tokens
	// under the window: a little room, never an overflow.
	pieces := splitText(body, m.encoderSequence-count(prefix), m.encoderSequence/8, count)
	chunks := make([]string, len(pieces))
	for index, piece := range pieces {
		chunks[index] = prefix + piece
	}
	return chunks
}

// splitText cuts text into chunks of at most maxTokens tokens, with about
// overlapTokens of shared text between neighbours. count reports a string's
// token count (the model's tokenizer in production, a word count in tests).
// Cuts prefer a paragraph, then a word boundary near the budget; binary search
// keeps the repeated token counting logarithmic instead of quadratic.
func splitText(text string, maxTokens, overlapTokens int, count func(string) int) []string {
	if text == "" {
		return nil
	}
	if maxTokens <= 0 {
		return []string{text}
	}
	var chunks []string
	remaining := text
	for remaining != "" {
		if count(remaining) <= maxTokens {
			chunks = append(chunks, remaining)
			break
		}
		// Longest prefix that fits: count grows with the prefix, so search.
		lo, hi := 1, len(remaining)-1
		for lo < hi {
			mid := lo + (hi-lo+1)/2
			if count(remaining[:mid]) <= maxTokens {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		cut := lo
		// Snap to a boundary in the second half so chunks rarely end mid-word.
		if idx := strings.LastIndexByte(remaining[:cut], '\n'); idx >= cut/2 {
			cut = idx + 1
		} else if idx := strings.LastIndexAny(remaining[:cut], " \t"); idx >= cut/2 {
			cut = idx + 1
		}
		chunks = append(chunks, remaining[:cut])

		// Advance to the smallest start whose tail fits the overlap budget.
		lo, hi = 0, cut
		for lo < hi {
			mid := (lo + hi) / 2
			if count(remaining[mid:cut]) <= overlapTokens {
				hi = mid
			} else {
				lo = mid + 1
			}
		}
		advance := lo
		if advance == 0 {
			// Even one byte exceeds the overlap: drop it rather than loop.
			advance = cut
		}
		remaining = remaining[advance:]
	}
	return chunks
}
