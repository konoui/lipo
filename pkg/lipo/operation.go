package lipo

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"os"
	"strconv"
	"strings"

	"github.com/konoui/lipo/pkg/ar"
	"github.com/konoui/lipo/pkg/lmacho"
	"github.com/konoui/lipo/pkg/util"
)

// matchArch reports whether o is the architecture of the flag name.
func matchArch[T lmacho.Object](o T, name string) bool {
	cpu, sub, ok := lmacho.ToCpu(name)
	return ok && lmacho.SameArch(o.CPU(), o.SubCPU(), cpu, sub)
}

func extract[T lmacho.Object](objects []T, cpuStrings ...string) []T {
	return util.Filter(objects, func(o T) bool {
		for _, v := range cpuStrings {
			if matchArch(o, v) {
				return true
			}
		}
		return false
	})
}

func extractFamily[T lmacho.Object](objects []T, cpuStrings ...string) []T {
	return util.Filter(objects, func(o T) bool {
		for _, v := range cpuStrings {
			if cpu, _, ok := lmacho.ToCpu(v); ok && o.CPU() == cpu {
				return true
			}
		}
		return false
	})
}

func remove[T lmacho.Object](objects []T, cpuStrings ...string) []T {
	return util.Filter(objects, func(o T) bool {
		for _, v := range cpuStrings {
			if matchArch(o, v) {
				return false
			}
		}
		return true
	})
}

// firstSameArch returns the indexes of the first pair of objects which have the same architecture.
func firstSameArch[T lmacho.Object](objects []T) (int, int, bool) {
	return firstSamePair(len(objects), func(i int) (lmacho.Cpu, lmacho.SubCpu) {
		return objects[i].CPU(), objects[i].SubCPU()
	})
}

// firstSamePair returns the indexes of the first pair of n architectures which are the same.
func firstSamePair(n int, archAt func(i int) (lmacho.Cpu, lmacho.SubCpu)) (int, int, bool) {
	for i := 0; i < n; i++ {
		ci, si := archAt(i)
		for j := i + 1; j < n; j++ {
			if cj, sj := archAt(j); lmacho.SameArch(ci, si, cj, sj) {
				return i, j, true
			}
		}
	}
	return 0, 0, false
}

// validateArchFlags checks that the flags are known and not specified multiple times.
// dupErr formats the error for flags[i] and flags[j] which are the same architecture.
func validateArchFlags(flags []string, dupErr func(i, j int) error) error {
	cpus := make([]lmacho.Cpu, len(flags))
	subs := make([]lmacho.SubCpu, len(flags))
	for i, f := range flags {
		cpu, sub, err := archFlag(f)
		if err != nil {
			return err
		}
		cpus[i], subs[i] = cpu, sub
	}
	if i, j, ok := firstSamePair(len(flags), func(i int) (lmacho.Cpu, lmacho.SubCpu) { return cpus[i], subs[i] }); ok {
		return dupErr(i, j)
	}
	return nil
}

func updateAlignBit(arches []Arch, segAligns []*SegAlignInput) error {
	if len(segAligns) == 0 {
		return nil
	}

	dup := util.Duplicates(segAligns, func(k *SegAlignInput) string { return k.Arch })
	if dup != nil {
		return fmt.Errorf("segalign %s specified multiple times", *dup)
	}

	for _, a := range segAligns {
		alignHex := a.AlignHex
		if strings.HasPrefix(alignHex, "0x") || strings.HasPrefix(alignHex, "0X") {
			alignHex = alignHex[2:]
		}
		align, err := strconv.ParseUint(alignHex, 16, 64)
		if err != nil {
			return fmt.Errorf("segalign %s not a proper hexadecimal number: %w", a.AlignHex, err)
		}

		if align == 0 || align&(align-1) != 0 {
			return fmt.Errorf("segalign %s (hex) must be a non-zero power of two", alignHex)
		}

		// https://github.com/apple-oss-distributions/cctools/blob/cctools-973.0.1/misc/lipo.c#LL74C42-L74C47
		const maxSectAlign = 1 << lmacho.AlignBitMax // 0x8000
		if align > maxSectAlign {
			return fmt.Errorf("segalign %s (hex) must equal to or less than %x (hex)", alignHex, maxSectAlign)
		}

		var arch Arch
		for i := range arches {
			if matchArch(arches[i], a.Arch) {
				arch = arches[i]
				break
			}
		}
		if arch == nil {
			return fmt.Errorf("segalign %s specified but resulting fat file does not contain that architecture", a.Arch)
		}

		// update align bit
		alignBit := uint32(bits.TrailingZeros64(align))
		arch.UpdateAlign(alignBit)
	}

	return nil
}

type inspectType int

const (
	inspectFat inspectType = iota + 1
	inspectThin
	inspectArchive
	inspectUnknown
)

func inspect(p string) (inspectType, error) {
	f, err := os.Open(p)
	if err != nil {
		return inspectUnknown, err
	}
	defer f.Close()

	buf := make([]byte, 40)
	n, err := f.Read(buf)
	if err != nil && !errors.Is(err, io.EOF) {
		return inspectUnknown, err
	}

	_, err = lmacho.NewFatIter(bytes.NewReader(buf[:n]))
	if err == nil {
		return inspectFat, nil
	}
	if errors.Is(err, lmacho.ErrThin) {
		return inspectThin, nil
	}

	_, err = ar.NewIter(bytes.NewReader(buf[:n]))
	if err == nil {
		return inspectArchive, nil
	}

	return inspectUnknown, &unknownFileError{path: p}
}
