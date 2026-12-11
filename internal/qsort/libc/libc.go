//go:build darwin && cgo

// Package libc calls qsort(3) and heapsort(3) of the macOS libc.
// It is a test oracle for the qsort package.
package libc

/*
#include <stdlib.h>

typedef struct {
	int key;
	int id;
} record;

// compares keys only so that the order of records with the same key shows how libc moves them
static int cmp_record(const void *a, const void *b) {
	int x = ((const record *)a)->key;
	int y = ((const record *)b)->key;
	return (x > y) - (x < y);
}

static void sort_qsort(record *r, size_t n) {
	qsort(r, n, sizeof(record), cmp_record);
}

static int sort_heapsort(record *r, size_t n) {
	return heapsort(r, n, sizeof(record), cmp_record);
}
*/
import "C"

import (
	"unsafe"
)

// Record is sorted by Key. ID identifies the record.
type Record struct {
	Key int32
	ID  int32
}

// Compare compares the keys of records like the C comparator.
func Compare(a, b Record) int {
	switch {
	case a.Key < b.Key:
		return -1
	case a.Key > b.Key:
		return 1
	default:
		return 0
	}
}

// Qsort sorts records by qsort(3).
func Qsort(rs []Record) {
	if len(rs) == 0 {
		return
	}
	C.sort_qsort((*C.record)(unsafe.Pointer(&rs[0])), C.size_t(len(rs)))
}

// HeapSort sorts records by heapsort(3).
func HeapSort(rs []Record) {
	if len(rs) == 0 {
		return
	}
	if C.sort_heapsort((*C.record)(unsafe.Pointer(&rs[0])), C.size_t(len(rs))) != 0 {
		panic("heapsort(3) failed")
	}
}
