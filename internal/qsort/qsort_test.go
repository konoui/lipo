package qsort_test

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/konoui/lipo/internal/qsort"
)

// killerInput returns an input which drives the quicksort into its worst case.
// See M. D. McIlroy, "A Killer Adversary for Quicksort" (1999).
func killerInput(n int) []int32 {
	gas := n // larger than any frozen value
	val := make([]int, n)
	for i := range val {
		val[i] = gas
	}
	nsolid, candidate := 0, 0
	freeze := func(x int) {
		val[x] = nsolid
		nsolid++
	}

	ptr := make([]int, n)
	for i := range ptr {
		ptr[i] = i
	}
	qsort.SortFunc(ptr, func(x, y int) int {
		if val[x] == gas && val[y] == gas {
			if x == candidate {
				freeze(x)
			} else {
				freeze(y)
			}
		}
		if val[x] == gas {
			candidate = x
		} else if val[y] == gas {
			candidate = y
		}
		return val[x] - val[y]
	})

	keys := make([]int32, n)
	for i, v := range val {
		keys[i] = int32(v)
	}
	return keys
}

func TestSortFunc_Sorted(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for n := range 300 {
		x := make([]int, n)
		for i := range x {
			x[i] = r.IntN(n/3 + 1)
		}
		qsort.SortFunc(x, cmp.Compare[int])
		if !slices.IsSorted(x) {
			t.Fatalf("not sorted: %v", x)
		}
	}
}

func TestSortFunc_SortedKillerInput(t *testing.T) {
	for _, n := range []int{8, 41, 100, 1000, 4096} {
		x := killerInput(n)
		qsort.SortFunc(x, cmp.Compare[int32])
		if !slices.IsSorted(x) {
			t.Fatalf("not sorted: %v", x)
		}
	}
}

func TestHeapSortFunc_Sorted(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for n := range 300 {
		x := make([]int, n)
		for i := range x {
			x[i] = r.IntN(n/3 + 1)
		}
		qsort.HeapSortFunc(x, cmp.Compare[int])
		if !slices.IsSorted(x) {
			t.Fatalf("not sorted: %v", x)
		}
	}
}
