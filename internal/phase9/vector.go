package phase9

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// pgvector support (Phase 9): parse the text form "[0.1,0.2,...]"
// (also accepting "(...)" and bare comma lists) and compute cosine /
// Euclidean distances in Go. This works on any dialect where the
// column text parses as a vector — no server extension required, at
// the cost of scanning rows client-side (capped, and reported).

// ParseVector parses "[1, 2, 3]" style vector text.
func ParseVector(text string) ([]float64, error) {
	s := strings.TrimSpace(text)
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	s = strings.TrimPrefix(s, "(")
	s = strings.TrimSuffix(s, ")")
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("empty vector")
	}
	parts := strings.Split(s, ",")
	vec := make([]float64, 0, len(parts))
	for _, part := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil {
			return nil, fmt.Errorf("bad vector element %q", strings.TrimSpace(part))
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("vector element is not finite: %q", strings.TrimSpace(part))
		}
		vec = append(vec, v)
	}
	return vec, nil
}

// CosineDistance returns 1 - cosine similarity (0 = same direction,
// 2 = opposite). Zero vectors have distance 1 to everything.
func CosineDistance(a, b []float64) (float64, error) {
	if len(a) != len(b) {
		return 0, fmt.Errorf("dimension mismatch: %d vs %d", len(a), len(b))
	}
	var dot, na, nb float64
	for i := range a {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 1, nil
	}
	sim := dot / (math.Sqrt(na) * math.Sqrt(nb))
	sim = max(-1, min(1, sim))
	return 1 - sim, nil
}

// L2Distance returns the Euclidean distance.
func L2Distance(a, b []float64) (float64, error) {
	if len(a) != len(b) {
		return 0, fmt.Errorf("dimension mismatch: %d vs %d", len(a), len(b))
	}
	var sum float64
	for i := range a {
		d := a[i] - b[i]
		sum += d * d
	}
	return math.Sqrt(sum), nil
}

// VectorDistance dispatches on metric ("cosine" | "l2").
func VectorDistance(metric string, a, b []float64) (float64, error) {
	switch strings.ToLower(metric) {
	case "cosine", "":
		return CosineDistance(a, b)
	case "l2", "euclidean":
		return L2Distance(a, b)
	default:
		return 0, fmt.Errorf("unknown metric %q (use cosine or l2)", metric)
	}
}
