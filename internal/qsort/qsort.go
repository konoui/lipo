/*-
 * Copyright 2023 konoui
 * Copyright (c) 1992, 1993
 *	The Regents of the University of California.  All rights reserved.
 *
 * Redistribution and use in source and binary forms, with or without
 * modification, are permitted provided that the following conditions
 * are met:
 * 1. Redistributions of source code must retain the above copyright
 *    notice, this list of conditions and the following disclaimer.
 * 2. Redistributions in binary form must reproduce the above copyright
 *    notice, this list of conditions and the following disclaimer in the
 *    documentation and/or other materials provided with the distribution.
 * 3. Neither the name of the University nor the names of its contributors
 *    may be used to endorse or promote products derived from this software
 *    without specific prior written permission.
 *
 * THIS SOFTWARE IS PROVIDED BY THE REGENTS AND CONTRIBUTORS ``AS IS'' AND
 * ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
 * IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE
 * ARE DISCLAIMED.  IN NO EVENT SHALL THE REGENTS OR CONTRIBUTORS BE LIABLE
 * FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
 * DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS
 * OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION)
 * HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT
 * LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY
 * OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF
 * SUCH DAMAGE.
 */

// Package qsort sorts slices in exactly the same order as qsort(3) and heapsort(3) of the Apple Libc.
//
// The sorts are not stable. Unlike [slices.SortFunc], elements which compare equal end up
// in the same order as the Apple Libc puts them, so that lipo writes slices of a fat file
// in the same order as Apple's lipo, which sorts them with qsort(3).
//
// The implementation is a port of
// https://github.com/apple-oss-distributions/Libc/blob/Libc-1752.120.2/stdlib/FreeBSD/qsort.c
// https://github.com/apple-oss-distributions/Libc/blob/Libc-1752.120.2/stdlib/FreeBSD/heapsort.c
package qsort

import "math/bits"

// SortFunc sorts x in ascending order as determined by cmp, in the same order as qsort(3).
// cmp(a, b) should return a negative number when a < b, a positive number when a > b
// and zero when a == b.
func SortFunc[S ~[]E, E any](x S, cmp func(a, b E) int) {
	quickSort(x, cmp, depthLimit(len(x)))
}

// depthLimit returns the recursion limit before falling back to heapsort, DEPTH(n) = 2 * (flsl(n) - 1).
func depthLimit(n int) int {
	return 2 * (bits.Len(uint(n)) - 1)
}

// quickSort is a quicksort from Bentley & McIlroy's "Engineering a Sort Function".
func quickSort[E any](a []E, cmp func(a, b E) int, depth int) {
	for {
		if depth <= 0 {
			heapSort(a, cmp)
			return
		}
		depth--

		// for sufficiently small inputs, just insertion sort
		if len(a) <= 7 {
			insertionSort(a, cmp, 0)
			return
		}

		lt, gt, swapped := partition(a, cmp)

		// nothing was swapped, so the input may be almost sorted. try insertion sort with a swap limit.
		// if it gives up, the partially sorted elements are partitioned as they are.
		if !swapped && insertionSort(a, cmp, 1+len(a)/4) {
			return
		}

		// recurse on the smaller partition, then iterate on the larger one to save stack space
		n := len(a)
		if lt <= gt {
			if lt > 1 {
				quickSort(a[:lt], cmp, depth)
			}
			if gt <= 1 {
				return
			}
			a = a[n-gt:]
		} else {
			if gt > 1 {
				quickSort(a[n-gt:], cmp, depth)
			}
			if lt <= 1 {
				return
			}
			a = a[:lt]
		}
	}
}

// pivot returns the index of the pseudomedian. small slices use 3 samples, large ones use 9.
func pivot[E any](a []E, cmp func(a, b E) int) int {
	n := len(a)
	l, m, r := 0, n/2, n-1
	if n > 40 {
		d := n / 8
		l = median(a, l, l+d, l+2*d, cmp)
		m = median(a, m-d, m, m+d, cmp)
		r = median(a, r-2*d, r-d, r, cmp)
	}
	return median(a, l, m, r, cmp)
}

// partition reorders a into |  <  |   =   |  >  | around the pivot and
// returns the lengths of the < and > parts. swapped reports whether any element was moved.
func partition[E any](a []E, cmp func(a, b E) int) (lt, gt int, swapped bool) {
	p := pivot(a, cmp)
	a[0], a[p] = a[p], a[0]

	// elements equal to the pivot are moved to both ends:
	// | = |  <  |  ?  |  >  | = |
	// 0   pa    pb  pc      pd  n
	n := len(a)
	pa, pb := 1, 1
	pc, pd := n-1, n-1
	for {
		for ; pb <= pc; pb++ {
			c := cmp(a[pb], a[0])
			if c > 0 {
				break
			}
			if c == 0 {
				swapped = true
				a[pa], a[pb] = a[pb], a[pa]
				pa++
			}
		}
		for ; pb <= pc; pc-- {
			c := cmp(a[pc], a[0])
			if c < 0 {
				break
			}
			if c == 0 {
				swapped = true
				a[pc], a[pd] = a[pd], a[pc]
				pd--
			}
		}
		if pb > pc {
			break
		}
		a[pb], a[pc] = a[pc], a[pb]
		swapped = true
		pb++
		pc--
	}

	// swap the = parts into the middle
	d := min(pa, pb-pa)
	swapRange(a, 0, pb-d, d)
	d = min(pd-pc, n-pd-1)
	swapRange(a, pb, n-d, d)

	return pb - pa, pd - pc, swapped
}

// insertionSort sorts a by insertion sort.
// It gives up and returns false when the number of swaps exceeds limit. Zero means no limit.
func insertionSort[E any](a []E, cmp func(a, b E) int, limit int) bool {
	swaps := 0
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && cmp(a[j-1], a[j]) > 0; j-- {
			a[j], a[j-1] = a[j-1], a[j]
			if limit > 0 {
				if swaps++; swaps > limit {
					return false
				}
			}
		}
	}
	return true
}

// median returns the index of the median of a[i], a[j] and a[k].
func median[E any](a []E, i, j, k int, cmp func(a, b E) int) int {
	if cmp(a[i], a[j]) < 0 {
		switch {
		case cmp(a[j], a[k]) < 0:
			return j
		case cmp(a[i], a[k]) < 0:
			return k
		default:
			return i
		}
	}
	switch {
	case cmp(a[j], a[k]) > 0:
		return j
	case cmp(a[i], a[k]) < 0:
		return i
	default:
		return k
	}
}

// swapRange swaps n elements starting at a[i] and a[j] in order.
func swapRange[E any](a []E, i, j, n int) {
	for k := range n {
		a[i+k], a[j+k] = a[j+k], a[i+k]
	}
}
