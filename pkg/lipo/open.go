package lipo

import (
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/konoui/lipo/pkg/lmacho"
)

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

type unknownFileError struct {
	path string
}

func (e *unknownFileError) Error() string {
	return "can't figure out the architecture type of: " + e.path
}
