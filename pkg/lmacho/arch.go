package lmacho

import (
	"debug/macho"
	"fmt"
	"math"
	"math/bits"

	"github.com/konoui/lipo/internal/qsort"
)

const (
	AlignBitMax   uint32 = 15
	AlignBitMin32 uint32 = 2
	AlignBitMin64 uint32 = 3
)

func SegmentAlignBit(f *macho.File) uint32 {
	cur := AlignBitMax
	for _, l := range f.Loads {
		if s, ok := l.(*macho.Segment); ok {
			alignBitMin := AlignBitMin64
			if s.Cmd == macho.LoadCmdSegment {
				alignBitMin = AlignBitMin32
			}
			align := GuessAlignBit(s.Addr, alignBitMin, AlignBitMax)
			if align < cur {
				cur = align
			}
		}
	}
	return cur
}

// GuessAlignBit guesses the alignment from the lowest set bit of addr.
func GuessAlignBit(addr uint64, min, max uint32) uint32 {
	if addr == 0 {
		return max
	}
	align := uint32(bits.TrailingZeros64(addr))

	if align < min {
		return min
	}
	if max < align {
		return max
	}
	return align
}

// https://github.com/apple-oss-distributions/cctools/blob/cctools-973.0.1/misc/lipo.c#L2677
func CmpArchFunc[T Object](i, j T) int {
	if i.CPU() == j.CPU() {
		return int((i.SubCPU() & ^MaskSubCpuType)) - int((j.SubCPU() & ^MaskSubCpuType))
	}

	if i.CPU() == TypeArm64 {
		return 1
	}
	if j.CPU() == TypeArm64 {
		return -1
	}

	return int(i.Align()) - int(j.Align())
}

// sortArches sorts and update offset by `arches`
func sortAndUpdateArches(arches []*FatArch, magic uint32) error {
	qsort.SortFunc(arches, CmpArchFunc)

	// update offset
	offset := FatHeaderSize() + FatArchHeaderSize(magic)*uint64(len(arches))
	for i := range arches {
		a := arches[i]
		if magic == MagicFat && !boundary32OK(a.Size()) {
			return fmt.Errorf("file too large to be in a fat file because the size field in struct fat_arch is only 32-bits and the size (%d) of %s exceeds that", a.Size(), a.name)
		}
		offset = align(offset, 1<<a.Align())
		if magic == MagicFat && !boundary32OK(offset) {
			return fmt.Errorf("fat file too large to be created because the offset field in struct fat_arch is only 32-bits and the offset (%d) for %s for architecture %s exceeds that",
				offset, a.name, ArchNameFromTypes(a.CPU(), a.SubCPU()))
		}
		a.faHdr.Offset = offset
		offset += a.Size()
	}

	return nil
}

func hasDuplicatesErr[T Object](arches []T) error {
	seenArches := make(map[uint64]bool, len(arches))
	for _, a := range arches {
		seenArch := (uint64(a.CPU()) << 32) | uint64(a.SubCPU())
		if o, k := seenArches[seenArch]; o || k {
			return fmt.Errorf("duplicate architecture %s", a.CPUString())
		}
		seenArches[seenArch] = true
	}

	return nil
}

func validateHideARM64Objects[T Object](objects []T, hideARM64 bool) error {
	if !hideARM64 {
		return nil
	}
	for _, obj := range objects {
		if obj.Type() != macho.TypeExec {
			return fmt.Errorf("-hideARM64 specified but thin file %s is not of type MH_EXECUTE", objectName(obj))
		}
	}
	return nil
}

func checkMaxAlignBit[T Object](arches []T) error {
	for _, a := range arches {
		if a.Align() > AlignBitMax {
			return fmt.Errorf("align (2^%d) too large of fat file (cputype (%d) cpusubtype (%d)) (maximum 2^%d)", a.Align(), a.CPU(), a.SubCPU()^MaskSubCpuType, AlignBitMax)
		}

	}
	return nil
}

func align(offset, v uint64) uint64 {
	return (offset + v - 1) / v * v
}

func boundary32OK(s uint64) (ok bool) {
	return s <= math.MaxUint32
}

func objectName(obj any) string {
	if n, ok := obj.(interface{ Name() string }); ok {
		return n.Name()
	}
	if fa, ok := obj.(*FatArch); ok {
		return fa.name
	}
	return ""
}
