package lipo

import (
	"fmt"
	"io"
	"slices"

	"github.com/konoui/lipo/pkg/lmacho"
)

type FatFile struct {
	lmacho.FatHeader
	Arches []Arch
	io.Closer
	// raw holds the slices in the same order as Arches
	raw []*lmacho.FatArch
}

// OpenFatFile opens and validates a fat file.
func OpenFatFile(p string) (*FatFile, error) {
	return openFatFile(p, false)
}

// openFatFile opens and validates a fat file.
// If shared is true, the file is closed when all arches are closed instead of FatFile.Close.
func openFatFile(p string, shared bool) (_ *FatFile, retErr error) {
	f, info, err := openFile(p)
	if err != nil {
		return nil, err
	}
	defer func() {
		if retErr != nil {
			f.Close()
		}
	}()

	iter, err := lmacho.NewFatIter(f)
	if err != nil {
		return nil, err
	}
	if err := validateFatHeader(p, iter.FatHeader, uint64(info.Size())); err != nil {
		return nil, err
	}

	ff, err := iter.FatFile()
	if err != nil {
		return nil, err
	}
	if err := validateFatArches(p, ff.Arches, uint64(info.Size())); err != nil {
		return nil, err
	}

	var closer io.Closer = f
	closers := slices.Repeat([]io.Closer{&nopCloser{}}, len(ff.Arches))
	if shared {
		// the file is closed when all arches are closed instead of FatFile.Close
		closer = &nopCloser{}
		closers = newSharedClosers(f, len(ff.Arches))
	}

	arches := make([]Arch, len(ff.Arches))
	for i := range ff.Arches {
		arches[i] = &arch{
			Object:       ff.Arches[i],
			name:         p,
			updatedAlign: ff.Arches[i].Align(),
			Closer:       closers[i],
		}
	}

	return &FatFile{
		Arches:    arches,
		FatHeader: ff.FatHeader,
		Closer:    closer,
		raw:       ff.Arches,
	}, nil
}

func validateFatHeader(p string, hdr lmacho.FatHeader, size uint64) error {
	headersSize := lmacho.FatHeaderSize() + uint64(hdr.NArch)*lmacho.FatArchHeaderSize(hdr.Magic)
	if headersSize > size {
		structName := "fat_arch"
		if hdr.Magic == lmacho.MagicFat64 {
			structName = "fat_arch_64"
		}
		return fmt.Errorf("truncated or malformed fat file (%s structs would extend past the end of the file) %s", structName, p)
	}
	return nil
}

func validateFatArches(p string, arches []*lmacho.FatArch, size uint64) error {
	for _, a := range arches {
		sub := a.SubCPU() & ^lmacho.MaskSubCpuType
		// Check offset+size without overflowing uint64. For fat64 both fields
		// are 64-bit and attacker-controlled, so a plain a.Offset()+a.Size()
		// can wrap around and slip past the end-of-file guard.
		if a.Offset() > size || a.Size() > size-a.Offset() {
			return fmt.Errorf("truncated or malformed fat file (offset plus size of cputype (%d) cpusubtype (%d) extends past the end of the file) %s",
				int32(a.CPU()), sub, p)
		}
		if a.Align() > lmacho.AlignBitMax {
			return fmt.Errorf("align (2^%d) too large of fat file %s (cputype (%d) cpusubtype (%d)) (maximum 2^%d)",
				a.Align(), p, int32(a.CPU()), sub, lmacho.AlignBitMax)
		}
		if a.Offset()%(1<<a.Align()) != 0 {
			return fmt.Errorf("offset %d of fat file %s (cputype (%d) cpusubtype (%d)) not aligned on its alignment (2^%d)",
				a.Offset(), p, int32(a.CPU()), sub, a.Align())
		}
	}
	if i, _, ok := firstSameArch(arches); ok {
		return fmt.Errorf("fat file %s contains two of the same architecture (cputype (%d) cpusubtype (%d))",
			p, int32(arches[i].CPU()), arches[i].SubCPU() & ^lmacho.MaskSubCpuType)
	}
	return nil
}
