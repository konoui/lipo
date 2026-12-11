/*-
 * Copyright 2023 konoui
 * Copyright (c) 1991, 1993
 *	The Regents of the University of California.  All rights reserved.
 *
 * This code is derived from software contributed to Berkeley by
 * Ronnie Kon at Mindcraft Inc., Kevin Lew and Elmer Yglesias.
 *
 * Redistribution and use in source and binary forms, with or without
 * modification, are permitted provided that the following conditions
 * are met:
 * 1. Redistributions of source code must retain the above copyright
 *    notice, this list of conditions and the following disclaimer.
 * 2. Redistributions in binary form must reproduce the above copyright
 *    notice, this list of conditions and the following disclaimer in the
 *    documentation and/or other materials provided with the distribution.
 * 4. Neither the name of the University nor the names of its contributors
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

package qsort

// HeapSortFunc sorts x in ascending order as determined by cmp, in the same order as heapsort(3).
func HeapSortFunc[S ~[]E, E any](x S, cmp func(a, b E) int) {
	heapSort(x, cmp)
}

// heapSort is a heapsort which rebuilds the heap by moving the hole to a leaf and then sifting up,
// as the Apple Libc does.
func heapSort[E any](a []E, cmp func(a, b E) int) {
	n := len(a)
	if n <= 1 {
		return
	}

	for i := n/2 - 1; i >= 0; i-- {
		siftDown(a, i, n, cmp)
	}

	// move the largest element to its final slot,
	// then put the displaced element back into the remaining heap.
	for n > 1 {
		n--
		v := a[n]
		a[n] = a[0]
		leaf := promoteToLeaf(a, n, cmp)
		siftUp(a, leaf, v, cmp)
	}
}

// siftDown moves a[i] down to its place in the heap a[:n].
func siftDown[E any](a []E, i, n int, cmp func(a, b E) int) {
	for {
		child := 2*i + 1
		if child >= n {
			return
		}
		if child+1 < n && cmp(a[child], a[child+1]) < 0 {
			child++
		}
		if cmp(a[child], a[i]) <= 0 {
			return
		}
		a[i], a[child] = a[child], a[i]
		i = child
	}
}

// promoteToLeaf fills the hole at the root of the heap a[:n] by moving the larger child up
// until the hole reaches a leaf, and returns the index of the leaf.
func promoteToLeaf[E any](a []E, n int, cmp func(a, b E) int) int {
	i := 0
	for {
		child := 2*i + 1
		if child >= n {
			return i
		}
		if child+1 < n && cmp(a[child], a[child+1]) < 0 {
			child++
		}
		a[i] = a[child]
		i = child
	}
}

// siftUp puts v into the hole at a[i] and moves it up to its place in the heap.
func siftUp[E any](a []E, i int, v E, cmp func(a, b E) int) {
	for i > 0 {
		parent := (i - 1) / 2
		if cmp(v, a[parent]) < 0 {
			break
		}
		a[i] = a[parent]
		i = parent
	}
	a[i] = v
}
