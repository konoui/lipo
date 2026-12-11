package lmacho_test

import (
	"testing"
	"time"

	"github.com/konoui/lipo/pkg/lmacho"
)

func TestGuessAlignBit(t *testing.T) {
	tests := []struct {
		addr     uint64
		min, max uint32
		want     uint32
	}{
		{addr: 0, min: 2, max: 15, want: 15},
		{addr: 0x4000, min: 2, max: 15, want: 14},
		{addr: 0x100000000, min: 3, max: 15, want: 15},
		{addr: 0x10, min: 3, max: 15, want: 4},
		{addr: 0x4, min: 3, max: 15, want: 3},
		// odd addresses: the lowest bit is bit 0
		{addr: 0x1001, min: 0, max: 15, want: 0},
		{addr: 0x1001, min: 2, max: 15, want: 2},
		{addr: 0x1, min: 2, max: 15, want: 2},
		{addr: 0x3, min: 0, max: 15, want: 0},
	}
	for _, tt := range tests {
		done := make(chan uint32, 1)
		go func() { done <- lmacho.GuessAlignBit(tt.addr, tt.min, tt.max) }()
		select {
		case got := <-done:
			if got != tt.want {
				t.Errorf("GuessAlignBit(0x%x, %d, %d) want: %d, got: %d", tt.addr, tt.min, tt.max, tt.want, got)
			}
		case <-time.After(time.Second):
			t.Errorf("GuessAlignBit(0x%x, %d, %d) does not return", tt.addr, tt.min, tt.max)
		}
	}
}
