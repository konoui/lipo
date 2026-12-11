package lipo

import (
	"fmt"

	"github.com/konoui/lipo/pkg/lmacho"
)

func (l *Lipo) Extract(arches ...string) error {
	return l.extract(false, arches)
}

func (l *Lipo) extract(family bool, arches []string) error {
	if err := validateOneInput(l.in); err != nil {
		return err
	}

	fatBin := l.in[0]
	perm, err := perm(fatBin)
	if err != nil {
		return err
	}

	op := "extract"
	if family {
		op = "extract_family"
	}
	ff, err := openFatInput(fatBin, op)
	if err != nil {
		return err
	}
	defer ff.Close()

	// apple lipo reports "-extract" for both -extract and -extract_family
	if err := validateArchFlags(arches, func(i, _ int) error {
		return fmt.Errorf("-extract %s specified multiple times", arches[i])
	}); err != nil {
		return err
	}

	match := extract[Arch]
	if family {
		match = extractFamily[Arch]
	}
	for _, a := range arches {
		if len(match(ff.Arches, a)) == 0 {
			return fmt.Errorf(noMatchFmt, "-extract "+a, fatBin)
		}
	}
	extracted := match(ff.Arches, arches...)

	if err := updateAlignBit(extracted, l.segAligns); err != nil {
		return err
	}

	// apple lipo does not create a fat file if -extract_family results in one arch
	if family && len(extracted) == 1 {
		return l.thin(perm, extracted[0])
	}

	fat64 := l.fat64 || ff.Magic == lmacho.MagicFat64
	return createFatBinary(l.out, extracted, perm, fat64, l.hideArm64)
}
