package lipo

import (
	"github.com/konoui/lipo/pkg/lmacho"
	"github.com/konoui/lipo/pkg/util"
)

func (l *Lipo) Archs() ([]string, error) {
	if err := validateOneInput(l.in); err != nil {
		return nil, err
	}

	in, err := openInput(l.in[0])
	if err != nil {
		return nil, err
	}
	defer in.Close()

	return util.Map(in.arches(), func(a lmacho.Object) string { return a.CPUString() }), nil
}
