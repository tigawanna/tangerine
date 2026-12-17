package embeddings

import (
	"fmt"
	"strings"
	"testing"
)

// words counts fields, standing in for the tokenizer: one word, one token.
func words(s string) int { return len(strings.Fields(s)) }

func TestSplitText(t *testing.T) {
	// 100 distinct words, so a shared tail is unambiguous.
	var b strings.Builder
	for i := range 100 {
		fmt.Fprintf(&b, "w%d ", i)
	}
	text := strings.TrimSpace(b.String())
	chunks := splitText(text, 10, 2, words)
	if len(chunks) < 2 {
		t.Fatalf("got %d chunks, want several", len(chunks))
	}
	for i, chunk := range chunks {
		if n := words(chunk); n == 0 || n > 10 {
			t.Fatalf("chunk %d has %d words, want 1..10 (%q)", i, n, chunk)
		}
	}
	// Every original word is still covered, in order.
	joined := strings.Join(chunks, " ")
	for _, word := range strings.Fields(text) {
		idx := strings.Index(joined, word)
		if idx < 0 {
			t.Fatalf("word %q missing from chunks", word)
		}
		joined = joined[idx+len(word):]
	}
	// Neighbours overlap: the second chunk starts inside the first one's tail.
	first, second := strings.Fields(chunks[0]), strings.Fields(chunks[1])
	overlap := 0
	for start := 0; start < len(first); start++ {
		n := len(first) - start
		if n > len(second) {
			continue
		}
		if strings.Join(first[start:], " ") == strings.Join(second[:n], " ") {
			overlap = n
			break
		}
	}
	if overlap == 0 || overlap > 2 {
		t.Fatalf("overlap = %d words, want 1..2: %q then %q", overlap, chunks[0], chunks[1])
	}
}

func TestSplitTextEdges(t *testing.T) {
	if got := splitText("", 10, 2, words); got != nil {
		t.Fatalf("empty = %v, want nil", got)
	}
	if got := splitText("hello world", 10, 2, words); len(got) != 1 || got[0] != "hello world" {
		t.Fatalf("short = %v, want one whole chunk", got)
	}
	// maxTokens smaller than the overlap must still make progress.
	if got := splitText("a b c d", 1, 100, words); len(got) != 4 {
		t.Fatalf("tiny budget = %v, want 4 chunks", got)
	}
	// A single long word is cut by bytes, not dropped.
	got := splitText(strings.Repeat("x", 50), 5, 1, func(s string) int { return len(s) / 5 })
	if len(got) < 2 || strings.Join(got, "") == "" {
		t.Fatalf("long word = %v", got)
	}
}
