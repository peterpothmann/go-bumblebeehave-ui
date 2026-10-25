package ui

import (
	"slices"
	"testing"
)

func TestFlowOrderStable(t *testing.T) {
	base := []flow{{0, 0, 5, 1, 3, colAccent, -1}, {0, 0, 2, 1, 3, colAccent, -1}, {0, 0, 2, 1, 3, colSecond, 1}, {0, 0, 9, 9, 7, colAccent, -1}}
	order := func(fs []flow) []flow {
		fs = slices.Clone(fs)
		slices.SortFunc(fs, flowOrder)
		return fs
	}
	want := order(base)
	for i := 0; i < 50; i++ {
		perm := slices.Clone(base)
		perm[i%4], perm[(i+1)%4] = perm[(i+1)%4], perm[i%4]
		if got := order(perm); !slices.Equal(got, want) {
			t.Fatalf("order depends on the input order: %v vs %v", got, want)
		}
	}
}
