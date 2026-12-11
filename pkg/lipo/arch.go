package lipo

import (
	"debug/macho"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"slices"
	"sync"

	"github.com/konoui/lipo/pkg/ar"
	"github.com/konoui/lipo/pkg/lmacho"
)

type FatFile struct {
	lmacho.FatHeader
	Arches []Arch
	io.Closer
	// raw holds the slices in the same order as Arches
	raw []*lmacho.FatArch
}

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

type Arch interface {
	lmacho.Object
	io.Closer
	Name() string
	UpdateAlign(uint32)
}

var _ Arch = &arch{}

type arch struct {
	lmacho.Object
	io.Closer
	name         string
	updatedAlign uint32
}

func (a *arch) Name() string {
	return a.name
}

func (a *arch) Align() uint32 {
	return a.updatedAlign
}

func (a *arch) UpdateAlign(alignBit uint32) {
	a.updatedAlign = alignBit
}

// rawObject presents a file whose type is unknown but its architecture is specified by -arch.
type rawObject struct {
	*io.SectionReader
	cpu    lmacho.Cpu
	subCpu lmacho.SubCpu
}

var _ lmacho.Object = &rawObject{}

func (r *rawObject) CPU() lmacho.Cpu       { return r.cpu }
func (r *rawObject) SubCPU() lmacho.SubCpu { return r.subCpu }
func (r *rawObject) Size() uint64          { return uint64(r.SectionReader.Size()) }
func (r *rawObject) Align() uint32         { return 0 }
func (r *rawObject) Type() macho.Type      { return 0 }
func (r *rawObject) CPUString() string     { return lmacho.ToCpuString(r.cpu, r.subCpu) }

type nopCloser struct{}

func (*nopCloser) Close() error {
	return nil
}

func close[T io.Closer](arches ...T) {
	for _, a := range arches {
		a.Close()
	}
}

// sharedCloser closes the underlying closer when Close has been called n times.
// It is used when multiple arches share a single file.
type sharedCloser struct {
	mu   sync.Mutex
	c    io.Closer
	refs int
}

func newSharedClosers(c io.Closer, n int) []io.Closer {
	sc := &sharedCloser{c: c, refs: n}
	ret := make([]io.Closer, n)
	for i := range ret {
		ret[i] = &sharedCloserRef{sc: sc}
	}
	return ret
}

func (s *sharedCloser) release() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refs--
	if s.refs == 0 {
		return s.c.Close()
	}
	return nil
}

type sharedCloserRef struct {
	once sync.Once
	sc   *sharedCloser
	err  error
}

func (r *sharedCloserRef) Close() error {
	r.once.Do(func() { r.err = r.sc.release() })
	return r.err
}

// openFile opens p and returns its file info. The caller must close the file.
func openFile(p string) (*os.File, fs.FileInfo, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, info, nil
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
		if a.Offset()+a.Size() > size {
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

// OpenArches opens inputs for -create. The caller must close all returned arches.
// On error, all opened files are closed.
// The 32-bit limits of fat files are checked when the fat file is written.
func OpenArches(inputs []*ArchInput) ([]Arch, error) {
	arches, _, err := openArches(inputs, true)
	return arches, err
}

// openArches opens inputs and checks the size of each input for fat32 like apple lipo.
// It returns whether fat64 is required. An archive larger than 4GB enables fat64 for the following inputs.
func openArches(inputs []*ArchInput, fat64 bool) (_ []Arch, _ bool, retErr error) {
	arches := make([]Arch, 0, len(inputs))
	defer func() {
		if retErr != nil {
			close(arches...)
		}
	}()

	for _, input := range inputs {
		opened, typ, err := openArch(input)
		if err != nil {
			return nil, false, err
		}
		arches = append(arches, opened...)

		switch typ {
		case inspectArchive:
			if opened[0].Size() > math.MaxUint32 {
				fat64 = true
			}
		case inspectThin, inspectUnknown:
			if err := checkFileSize(opened[0], fat64); err != nil {
				return nil, false, err
			}
		}
	}

	if i, j, ok := firstSameArch(arches); ok {
		if name, ok := lmacho.ArchNameIfKnown(arches[j].CPU(), arches[j].SubCPU()); ok {
			return nil, false, fmt.Errorf("%s and %s have the same architectures (%s) and can't be in the same fat output file",
				arches[i].Name(), arches[j].Name(), name)
		}
		return nil, false, fmt.Errorf("%s and %s have the same architectures (cputype (%d) and cpusubtype (%d)) and can't be in the same fat output file",
			arches[i].Name(), arches[j].Name(), int32(arches[i].CPU()), arches[i].SubCPU() & ^lmacho.MaskSubCpuType)
	}

	return arches, fat64, nil
}

// checkFileSize checks the size of an input since the size field of fat_arch is 32 bits.
func checkFileSize(a Arch, fat64 bool) error {
	if !fat64 && a.Size() > math.MaxUint32 {
		return fmt.Errorf("file too large to be in a fat file because the size field in struct fat_arch is only 32-bits and the size (%d) of %s exceeds that", a.Size(), a.Name())
	}
	return nil
}

// archFlag returns the cputype and cpusubtype of the -arch flag
func archFlag(name string) (lmacho.Cpu, lmacho.SubCpu, error) {
	cpu, sub, ok := lmacho.ToCpu(name)
	if !ok {
		return 0, 0, fmt.Errorf(unsupportedArchFmt, name)
	}
	return cpu, sub, nil
}

func checkArch(input *ArchInput, cpu lmacho.Cpu, sub lmacho.SubCpu) error {
	flagCpu, flagSub, err := archFlag(input.Arch)
	if err != nil {
		return err
	}
	if flagCpu != cpu {
		return fmt.Errorf("specified architecture type (%s) for file (%s) does not match its cputype (%d) and cpusubtype (%d) (should be cputype (%d) and cpusubtype (%d))",
			input.Arch, input.Bin, int32(cpu), sub & ^lmacho.MaskSubCpuType, int32(flagCpu), flagSub & ^lmacho.MaskSubCpuType)
	}
	return nil
}

// openArch opens an input. If the input is unknown but -arch is specified, it is opened as a raw file.
func openArch(input *ArchInput) ([]Arch, inspectType, error) {
	typ, err := inspect(input.Bin)
	if err != nil {
		var ue *unknownFileError
		if errors.As(err, &ue) && input.Arch != "" {
			a, err := openRaw(input)
			if err != nil {
				return nil, typ, err
			}
			return []Arch{a}, typ, nil
		}
		return nil, typ, err
	}
	arches, err := openArchType(input, typ)
	return arches, typ, err
}

// openArchType opens an input whose type is already inspected.
func openArchType(input *ArchInput, typ inspectType) ([]Arch, error) {
	switch typ {
	case inspectThin:
		a, err := openThin(input.Bin)
		if err != nil {
			return nil, err
		}
		if input.Arch != "" {
			if err := checkArch(input, a.CPU(), a.SubCPU()); err != nil {
				a.Close()
				return nil, err
			}
		}
		return []Arch{a}, nil
	case inspectArchive:
		archive, err := OpenArchive(input.Bin)
		if err != nil {
			return nil, err
		}
		if err := resolveArchiveArch(archive, input); err != nil {
			archive.Close()
			return nil, err
		}
		return []Arch{archive}, nil
	case inspectFat:
		if input.Arch != "" {
			return nil, fmt.Errorf("architecture specified for fat input file: %s (architectures can't be specified for fat input files)", input.Bin)
		}
		// arches share the fat file. the file is closed when all arches are closed
		fat, err := openFatFile(input.Bin, true)
		if err != nil {
			return nil, err
		}
		return fat.Arches, nil
	default:
		return nil, &unknownFileError{path: input.Bin}
	}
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

func openThin(p string) (_ Arch, retErr error) {
	f, info, err := openFile(p)
	if err != nil {
		return nil, err
	}
	defer func() {
		if retErr != nil {
			f.Close()
		}
	}()

	sr := io.NewSectionReader(f, 0, info.Size())
	obj, err := lmacho.NewArch(sr)
	if err != nil {
		fe := &lmacho.FormatError{}
		if errors.As(err, &fe) {
			return nil, &unknownFileError{path: p}
		}
		return nil, err
	}
	return &arch{
		Object:       obj,
		name:         p,
		updatedAlign: obj.Align(),
		Closer:       f,
	}, nil
}

// openRaw opens a file whose type is unknown with the architecture specified by -arch
func openRaw(input *ArchInput) (Arch, error) {
	cpu, sub, err := archFlag(input.Arch)
	if err != nil {
		return nil, err
	}
	f, info, err := openFile(input.Bin)
	if err != nil {
		return nil, err
	}
	return &arch{
		Object:       &rawObject{SectionReader: io.NewSectionReader(f, 0, info.Size()), cpu: cpu, subCpu: sub},
		name:         input.Bin,
		updatedAlign: 0,
		Closer:       f,
	}, nil
}

// openReplacement opens a replacement file for -replace.
func openReplacement(input *ReplaceInput, fat64 bool) (_ Arch, retErr error) {
	flagCpu, flagSub, err := archFlag(input.Arch)
	if err != nil {
		return nil, err
	}

	var a Arch
	typ, err := inspect(input.Bin)
	var ue *unknownFileError
	switch {
	case errors.As(err, &ue):
		a, err = openRaw(input)
		if err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	case typ == inspectFat:
		return nil, fmt.Errorf("replacement file: %s is a fat file (must be a thin file)", input.Bin)
	case typ == inspectThin:
		a, err = openThin(input.Bin)
		if err != nil {
			return nil, err
		}
	case typ == inspectArchive:
		archive, err := OpenArchive(input.Bin)
		if err != nil {
			return nil, err
		}
		// apple lipo uses 2^2 for a replacement archive regardless of the cputype
		archive.updatedAlign = lmacho.AlignBitMin32
		a = archive
	default:
		return nil, &unknownFileError{path: input.Bin}
	}
	defer func() {
		if retErr != nil {
			a.Close()
		}
	}()

	if err := checkFileSize(a, fat64); err != nil {
		return nil, err
	}

	if !lmacho.SameArch(a.CPU(), a.SubCPU(), flagCpu, flagSub) {
		return nil, fmt.Errorf("specified architecture: %s for replacement file: %s does not match the file's architecture", input.Arch, input.Bin)
	}
	return a, nil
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

type unknownFileError struct {
	path string
}

func (e *unknownFileError) Error() string {
	return "can't figure out the architecture type of: " + e.path
}
