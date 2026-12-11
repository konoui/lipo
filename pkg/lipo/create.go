package lipo

import (
	"errors"
	"io"
	"os"
	"slices"

	"github.com/konoui/lipo/pkg/lmacho"
	"github.com/konoui/lipo/pkg/util"
)

func (l *Lipo) Create() error {
	archInputs := append(slices.Clone(l.arches), util.Map(l.in, func(v string) *ArchInput { return &ArchInput{Bin: v} })...)
	if len(archInputs) == 0 {
		return errNoInput
	}

	arches, fat64, err := openArches(archInputs, l.fat64)
	if err != nil {
		return err
	}
	defer close(arches...)
	fat64 = fat64 || autoFat64(arches)

	if err := updateAlignBit(arches, l.segAligns); err != nil {
		return err
	}

	// apple lipo will use a last file permission
	// https://github.com/apple-oss-distributions/cctools/blob/cctools-973.0.1/misc/lipo.c#L1124
	perm, err := perm(arches[len(arches)-1].Name())
	if err != nil {
		return err
	}

	return createFatBinary(l.out, arches, perm, fat64, l.hideArm64)
}

func createFatBinary[T Arch](path string, arches []T, perm os.FileMode, fat64 bool, hideARM64 bool) error {
	if len(arches) == 0 {
		return errors.New("no inputs would result in an empty fat file")
	}

	// -hideARM64 is validated by lmacho.CreateFat
	return writeAtomic(path, perm, func(w io.Writer) error {
		return lmacho.CreateFat(w, arches, fat64, hideARM64)
	})
}
