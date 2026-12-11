//go:build darwin && cgo

package qsort_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/konoui/lipo/internal/qsort"
	"github.com/konoui/lipo/internal/qsort/libc"
)

// These tests compare the order of elements, including elements with the same key,
// with qsort(3) and heapsort(3) of the macOS libc.

func toRecords(keys []int32) []libc.Record {
	rs := make([]libc.Record, len(keys))
	for i, k := range keys {
		rs[i] = libc.Record{Key: k, ID: int32(i)}
	}
	return rs
}

func assertSameAsLibc(t *testing.T, name string, keys []int32) {
	t.Helper()
	want, got := toRecords(keys), toRecords(keys)
	libc.Qsort(want)
	qsort.SortFunc(got, libc.Compare)
	if !slices.Equal(want, got) {
		t.Fatalf("%s (n=%d): the order differs from qsort(3)\nkeys: %v\nwant: %v\ngot:  %v", name, len(keys), keys, want, got)
	}
}

func assertHeapSortSameAsLibc(t *testing.T, name string, keys []int32) {
	t.Helper()
	want, got := toRecords(keys), toRecords(keys)
	libc.HeapSort(want)
	qsort.HeapSortFunc(got, libc.Compare)
	if !slices.Equal(want, got) {
		t.Fatalf("%s (n=%d): the order differs from heapsort(3)\nkeys: %v\nwant: %v\ngot:  %v", name, len(keys), keys, want, got)
	}
}

// testInputs returns the inputs of Bentley & McIlroy, "Engineering a Sort Function" (1993).
func testInputs(n int) map[string][]int32 {
	ret := map[string][]int32{}
	seed := uint32(n)
	random := func() int {
		// xorshift for reproducible inputs
		seed ^= seed << 13
		seed ^= seed >> 17
		seed ^= seed << 5
		return int(seed >> 1)
	}

	for m := 1; m < 2*n || m == 1; m *= 2 {
		dists := map[string]func(i int, j, k *int) int{
			"sawtooth": func(i int, _, _ *int) int { return i % m },
			"rand":     func(int, *int, *int) int { return random() % m },
			"stagger":  func(i int, _, _ *int) int { return (i*m + i) % n },
			"plateau":  func(i int, _, _ *int) int { return min(i, m) },
			"shuffle": func(_ int, j, k *int) int {
				if random()%m != 0 {
					*j += 2
					return *j
				}
				*k += 2
				return *k
			},
		}
		for dname, dist := range dists {
			x := make([]int32, n)
			j, k := 0, 1
			for i := range x {
				x[i] = int32(dist(i, &j, &k))
			}

			mods := map[string]func([]int32) []int32{
				"copy":          func(x []int32) []int32 { return x },
				"reverse":       func(x []int32) []int32 { slices.Reverse(x); return x },
				"reverse_front": func(x []int32) []int32 { slices.Reverse(x[:n/2]); return x },
				"reverse_back":  func(x []int32) []int32 { slices.Reverse(x[n/2:]); return x },
				"sorted":        func(x []int32) []int32 { slices.Sort(x); return x },
				"dither": func(x []int32) []int32 {
					for i := range x {
						x[i] += int32(i % 5)
					}
					return x
				},
			}
			for mname, mod := range mods {
				ret[fmt.Sprintf("%s/%s/m=%d", dname, mname, m)] = mod(slices.Clone(x))
			}
		}
	}
	return ret
}

func testSizes() []int {
	sizes := []int{}
	for n := 0; n <= 64; n++ {
		sizes = append(sizes, n)
	}
	return append(sizes, 100, 1023, 1024, 1025)
}

func TestSortFunc_SameAsLibc(t *testing.T) {
	for _, n := range testSizes() {
		for name, keys := range testInputs(n) {
			assertSameAsLibc(t, name, keys)
		}
	}
}

func TestSortFunc_SameAsLibc_KillerInput(t *testing.T) {
	// the killer inputs reach the recursion limit and switch to heapsort.
	// keys are divided to have duplicates since the order of distinct keys does not depend on the algorithm.
	for _, n := range []int{8, 41, 100, 1000, 4096} {
		for _, div := range []int32{1, 2, 3, 8} {
			keys := killerInput(n)
			for i := range keys {
				keys[i] /= div
			}
			assertSameAsLibc(t, fmt.Sprintf("killer/div=%d", div), keys)
		}
	}
}

func TestHeapSortFunc_SameAsLibc(t *testing.T) {
	for _, n := range testSizes() {
		for name, keys := range testInputs(n) {
			assertHeapSortSameAsLibc(t, name, keys)
		}
	}
}

func FuzzSortFunc_SameAsLibc(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{3, 1, 2})
	f.Add([]byte("the quick brown fox jumps over the lazy dog and keeps running far away"))
	f.Fuzz(func(t *testing.T, data []byte) {
		keys := make([]int32, len(data))
		for i, b := range data {
			// a small range of keys produces many duplicates
			keys[i] = int32(b % 16)
		}
		assertSameAsLibc(t, "fuzz", keys)
		assertHeapSortSameAsLibc(t, "fuzz", keys)
	})
}
