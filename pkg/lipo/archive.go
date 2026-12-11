package lipo

import (
	"debug/macho"
	"encoding/binary"
	"fmt"
	"io"

	"github.com/konoui/lipo/pkg/ar"
	"github.com/konoui/lipo/pkg/lmacho"
)

// Archive presents an archive file (static library) as a thin file.
type Archive struct {
	io.Closer
	cpu          lmacho.Cpu
	subCpu       lmacho.SubCpu
	size         uint64
	name         string
	updatedAlign uint32
	sr           *io.SectionReader
}

func (a *Archive) CPUString() string {
	return lmacho.ToCpuString(a.cpu, a.subCpu)
}

func (a *Archive) CPU() lmacho.Cpu {
	return a.cpu
}

func (a *Archive) SubCPU() lmacho.SubCpu {
	return a.subCpu
}

func (a *Archive) Align() uint32 {
	return a.updatedAlign
}

// https://github.com/apple-oss-distributions/cctools/blob/cctools-1021.4/misc/lipo.c#L1474-L1496
func defaultArchiveAlign(cpu lmacho.Cpu) uint32 {
	if cpu&lmacho.CPUArch64 > 0 {
		return lmacho.AlignBitMin64
	}
	return lmacho.AlignBitMin32
}

func (a *Archive) Size() uint64 {
	return a.size
}

// Type returns 0 since an archive is not a mach-o file
func (a *Archive) Type() macho.Type {
	return 0
}

func (a *Archive) Name() string {
	return a.name
}

func (a *Archive) UpdateAlign(alignBit uint32) {
	a.updatedAlign = alignBit
}

func (a *Archive) Read(b []byte) (int, error) {
	return a.sr.Read(b)
}

func (a *Archive) ReadAt(b []byte, off int64) (int, error) {
	return a.sr.ReadAt(b, off)
}

func resolveArchiveArch(archive *Archive, input *ArchInput) error {
	if input.Arch == "" {
		if archive.cpu == 0 {
			return fmt.Errorf("archive with no architecture specification: %s (can't determine architecture for it)", input.Bin)
		}
		return nil
	}

	if archive.cpu == 0 {
		cpu, sub, err := archFlag(input.Arch)
		if err != nil {
			return err
		}
		// apple lipo determines the alignment before applying -arch, i.e. with cputype 0
		archive.cpu, archive.subCpu = cpu, sub
		return nil
	}
	return checkArch(input, archive.cpu, archive.subCpu)
}

// OpenArchive opens an archive file and determines its architecture from the mach-o members.
// If the archive has no mach-o members, CPU() returns 0.
func OpenArchive(p string) (_ *Archive, retErr error) {
	ra, info, err := openFile(p)
	if err != nil {
		return nil, err
	}
	defer func() {
		if retErr != nil {
			ra.Close()
		}
	}()

	size := info.Size()
	if size == int64(len(ar.MagicHeader)) {
		return nil, fmt.Errorf("empty archive with no architecture specification: %s (can't determine architecture for it)", p)
	}

	iter, err := ar.NewIter(ra)
	if err != nil {
		return nil, err
	}

	var cpu lmacho.Cpu
	var subCpu lmacho.SubCpu
	for f, err := range iter.Next() {
		if err != nil {
			return nil, err
		}

		var buf [lmacho.MachHeaderSize]byte
		n, _ := f.ReadAt(buf[:], 0)
		if n >= 4 {
			if m := binary.BigEndian.Uint32(buf[:4]); m == lmacho.MagicFat || m == lmacho.MagicFat64 {
				return nil, fmt.Errorf("archive member %s(%s) is a fat file (not allowed in an archive)", p, f.Name)
			}
		}

		mh, ok := lmacho.ParseMachHeader(buf[:n])
		if !ok {
			// not a mach-o member such as __.SYMDEF
			continue
		}

		if cpu == 0 {
			cpu, subCpu = mh.Cpu, mh.SubCpu
			continue
		}

		mismatch := cpu != mh.Cpu
		switch mh.Cpu {
		case lmacho.TypeArm, lmacho.TypeX86_64, lmacho.TypeArm64:
			mismatch = mismatch || subCpu != mh.SubCpu
		}
		if mismatch {
			return nil, fmt.Errorf("archive member %s(%s) cputype (%d) and cpusubtype (%d) does not match previous archive members cputype (%d) and cpusubtype (%d) (all members must match)",
				p, f.Name, int32(mh.Cpu), mh.SubCpu & ^lmacho.MaskSubCpuType, int32(cpu), subCpu & ^lmacho.MaskSubCpuType)
		}
	}

	return &Archive{
		Closer:       ra,
		cpu:          cpu,
		subCpu:       subCpu,
		size:         uint64(size),
		name:         p,
		updatedAlign: defaultArchiveAlign(cpu),
		sr:           io.NewSectionReader(ra, 0, size),
	}, nil
}
