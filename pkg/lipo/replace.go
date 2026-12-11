package lipo

import (
	"fmt"

	"github.com/konoui/lipo/pkg/lmacho"
	"github.com/konoui/lipo/pkg/util"
)

func (l *Lipo) Replace(inputs []*ReplaceInput) error {
	if err := validateOneInput(l.in); err != nil {
		return err
	}

	fatBin := l.in[0]
	perm, err := perm(fatBin)
	if err != nil {
		return err
	}

	ff, err := openFatInput(fatBin, "replace")
	if err != nil {
		return err
	}
	defer ff.Close()

	fat64 := l.fat64 || ff.Magic == lmacho.MagicFat64

	flags := util.Map(inputs, func(in *ReplaceInput) string { return in.Arch })
	if err := validateArchFlags(flags, func(_, j int) error {
		return fmt.Errorf("-replace %s <file_name> specified multiple times", flags[j])
	}); err != nil {
		return err
	}

	// replace slices in place to keep the order of slices
	newArches := append([]Arch{}, ff.Arches...)
	for _, in := range inputs {
		replacement, err := openReplacement(in, fat64)
		if err != nil {
			return err
		}
		defer replacement.Close()

		found := false
		for j := range newArches {
			if matchArch(newArches[j], in.Arch) {
				newArches[j] = replacement
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf(noMatchFmt, "-replace "+in.Arch+" <file_name>", fatBin)
		}
	}

	if err := updateAlignBit(newArches, l.segAligns); err != nil {
		return err
	}

	return createFatBinary(l.out, newArches, perm, fat64, l.hideArm64)
}
