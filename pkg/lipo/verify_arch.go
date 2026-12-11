package lipo

import (
	"fmt"

	"github.com/konoui/lipo/pkg/lmacho"
)

func (l *Lipo) VerifyArch(arches ...string) (bool, error) {
	if err := validateOneInput(l.in); err != nil {
		return false, err
	}
	for _, a := range arches {
		if !lmacho.IsSupportedCpu(a) {
			return false, fmt.Errorf(unsupportedArchFmt, a)
		}
	}

	in, err := openInput(l.in[0])
	if err != nil {
		return false, err
	}
	defer in.Close()

	for _, a := range arches {
		if len(extract(in.arches(), a)) == 0 {
			return false, nil
		}
	}
	return true, nil
}
