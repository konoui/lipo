package lmacho_test

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/konoui/lipo/pkg/ar"
	"github.com/konoui/lipo/pkg/lmacho"
	"github.com/konoui/lipo/pkg/testlipo"
)

var bm = testlipo.NewBinManager(os.TempDir())

func TestNewFatIter(t *testing.T) {
	tests := []struct {
		name      string
		setupper  func(t *testing.T) (string, int)
		validator func(*testing.T, io.ReaderAt)
	}{
		{
			name: "fat",
			setupper: func(t *testing.T) (string, int) {
				p := testlipo.Setup(t, bm, []string{"arm64", "x86_64"})
				return p.FatBin, 2
			},
			validator: func(t *testing.T, ra io.ReaderAt) {
				_, err := macho.NewFile(ra)
				if err != nil {
					t.Errorf("macho.NewFile failed: %v", err)
				}
			},
		},
		{
			name: "hidden fat",
			setupper: func(t *testing.T) (string, int) {
				p := testlipo.Setup(t, bm,
					[]string{"armv7k", "arm64", "arm64e"},
					testlipo.WithHideArm64(true))
				return p.FatBin, 3
			},
			validator: func(t *testing.T, ra io.ReaderAt) {
				_, err := macho.NewFile(ra)
				if err != nil {
					t.Errorf("macho.NewFile failed: %v", err)
				}
			},
		},
		{
			name: "archive fat",
			setupper: func(t *testing.T) (string, int) {
				return "./../ar/testdata/fat-arm64-amd64-func1", 2
			},
			validator: func(t *testing.T, ra io.ReaderAt) {
				_, err := ar.NewIter(ra)
				if err != nil {
					t.Errorf("ar.NewFatIter failed: %v", err)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, got := tt.setupper(t)
			//			t.Log("fat file", p)
			f, err := os.Open(p)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()

			iter, err := lmacho.NewFatIter(f)
			if err != nil {
				t.Errorf("NewFatITer() error = %v", err)
				return
			}

			narch := 0
			for obj, err := range iter.Next() {
				if err != nil {
					t.Fatal(err)
				}

				tt.validator(t, obj)

				narch++
			}

			if narch != got {
				t.Errorf("want: %d, got: %d", narch, got)
			}
		})
	}
}

func TestNewFatIter_BigEndianThin(t *testing.T) {
	// a big endian mach header of ppc
	hdr := binary.BigEndian.AppendUint32(nil, macho.Magic32)
	hdr = binary.BigEndian.AppendUint32(hdr, uint32(lmacho.TypePpc))
	hdr = append(hdr, make([]byte, 24)...)
	if _, err := lmacho.NewFatIter(bytes.NewReader(hdr)); !errors.Is(err, lmacho.ErrThin) {
		t.Errorf("want ErrThin, got %v", err)
	}
}

// hidden arches must reside before the smallest offset of the arches, not the offset of the first arch.
func TestNewFatFile_HiddenArchBeforeSmallestOffset(t *testing.T) {
	const headersEnd = 8 + 20*2
	putArch := func(b []byte, cpu lmacho.Cpu, offset, size uint32) []byte {
		for _, v := range []uint32{uint32(cpu), 0, offset, size, 0} {
			b = binary.BigEndian.AppendUint32(b, v)
		}
		return b
	}
	b := binary.BigEndian.AppendUint32(nil, macho.MagicFat)
	b = binary.BigEndian.AppendUint32(b, 2)
	b = putArch(b, lmacho.TypeX86_64, 0x1000, 0x10)
	// the second arch starts right after the headers.
	// its contents look like a fat_arch of arm64 but it is not a hidden arch.
	b = putArch(b, lmacho.TypeArm, headersEnd, 20)
	b = putArch(b, lmacho.TypeArm64, 0, 0)
	b = append(b, make([]byte, 0x1010-len(b))...)

	ff, err := lmacho.NewFatFile(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if len(ff.Arches) != 2 {
		t.Errorf("want 2 arches, got %d", len(ff.Arches))
	}
}
