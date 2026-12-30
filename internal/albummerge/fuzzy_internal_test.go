package albummerge

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFuzzySimilarityMatchesSequenceMatcherRatio(t *testing.T) {
	tests := []struct {
		a    string
		b    string
		want float64
	}{
		{a: "alpha beta gamma", b: "alpha beta delta", want: 0.75},
		{a: "god", b: "gold", want: 0.8571428571428571},
		{a: "ab", b: "ba", want: 0.5},
		{a: "ochen strashnaja molli 3 chast 1", b: "ochen strashnaja molli 3 pt 1", want: 0.9180327868852459},
		{a: "song part 1", b: "song pt 1", want: 0.9},
		{a: "грустная девчонка", b: "grustnaja devchonka", want: 0.05555555555555555},
	}
	for _, tc := range tests {
		assert.InDelta(t, tc.want, fuzzySimilarity(tc.a, tc.b), 1e-9, "%q vs %q", tc.a, tc.b)
	}
}
