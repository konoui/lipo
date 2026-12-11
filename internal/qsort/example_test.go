package qsort_test

import (
	"cmp"
	"fmt"
	"slices"
	"testing"

	"github.com/konoui/lipo/internal/qsort"
)

func ExampleSortFunc() {
	type arch struct {
		name  string
		align int
	}
	arches := []arch{{"arm64", 14}, {"x86_64", 12}, {"i386", 12}, {"armv7", 14}}

	// elements with the same align are ordered as qsort(3) of the Apple Libc does
	qsort.SortFunc(arches, func(a, b arch) int { return cmp.Compare(a.align, b.align) })
	fmt.Println(arches)
	// Output: [{x86_64 12} {i386 12} {arm64 14} {armv7 14}]
}

func TestSortFunc_NamedSliceType(t *testing.T) {
	type ints []int
	x := ints{3, 1, 2}
	qsort.SortFunc(x, cmp.Compare[int])
	if !slices.Equal(x, ints{1, 2, 3}) {
		t.Errorf("got %v", x)
	}
}
