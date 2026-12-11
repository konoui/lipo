package lipo

import (
	"errors"
	"fmt"

	"github.com/konoui/lipo/pkg/lmacho"
)

func (l *Lipo) Remove(arches ...string) (err error) {
	if err := validateOneInput(l.in); err != nil {
		return err
	}

	fatBin := l.in[0]
	perm, err := perm(fatBin)
	if err != nil {
		return err
	}

	ff, err := openFatInput(fatBin, "remove")
	if err != nil {
		return err
	}
	defer ff.Close()

	if err := validateArchFlags(arches, func(i, _ int) error {
		return fmt.Errorf("-remove %s specified multiple times", arches[i])
	}); err != nil {
		return err
	}

	for _, a := range arches {
		if len(extract(ff.Arches, a)) == 0 {
			return fmt.Errorf(noMatchFmt, "-remove "+a, fatBin)
		}
	}

	removed := remove(ff.Arches, arches...)
	if len(removed) == 0 {
		return errors.New("-remove's specified would result in an empty fat file")
	}

	if err := updateAlignBit(removed, l.segAligns); err != nil {
		return err
	}

	fat64 := l.fat64 || ff.Magic == lmacho.MagicFat64
	return createFatBinary(l.out, removed, perm, fat64, l.hideArm64)
}
