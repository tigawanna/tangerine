package embeddings

import "math"

// truncate keeps the first n numbers and scales them back to length 1, so
// cosine distance stays meaningful (same as CraVfted's). A vector already n
// long (or shorter) is only re-normalized.
func truncate(vector []float32, n int) []float32 {
	// min is a builtin since Go 1.21. The slice expression would share the
	// backing array, so copy into a fresh slice we own.
	cut := make([]float32, min(n, len(vector)))
	copy(cut, vector)
	var sum float64
	for _, value := range cut {
		sum += float64(value) * float64(value)
	}
	if sum == 0 {
		return cut
	}
	scale := float32(1 / math.Sqrt(sum))
	for index := range cut {
		cut[index] *= scale
	}
	return cut
}
