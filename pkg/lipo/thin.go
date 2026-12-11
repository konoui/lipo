package lipo

import (
	"fmt"
	"io"
	"os"

	"github.com/konoui/lipo/pkg/lmacho"
)

func (l *Lipo) Thin(arch string) error {
	if err := validateOneInput(l.in); err != nil {
		return err
	}

	if !lmacho.IsSupportedCpu(arch) {
		return fmt.Errorf(unsupportedArchFmt, arch)
	}

	fatBin := l.in[0]
	info, err := os.Stat(fatBin)
	if err != nil {
		return err
	}

	ff, err := openFatInput(fatBin, "thin")
	if err != nil {
		return err
	}
	defer ff.Close()

	extracted := extract(ff.Arches, arch)
	if len(extracted) == 0 {
		return fmt.Errorf("fat input file (%s) does not contain the specified architecture (%s) to thin it to", fatBin, arch)
	}

	if err := l.thin(permOf(info), extracted[0]); err != nil {
		return err
	}

	// apple lipo keeps the access and modification times of the input for -thin
	atime, mtime := fileTimes(info)
	return os.Chtimes(l.out, atime, mtime)
}

func (l *Lipo) thin(perm os.FileMode, arch Arch) error {
	return writeAtomic(l.out, perm, func(w io.Writer) error {
		if _, err := io.CopyN(w, arch, int64(arch.Size())); err != nil {
			return fmt.Errorf("error write binary data: %w", err)
		}
		return nil
	})
}
