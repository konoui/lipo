package lipo

import (
	"fmt"
	"io"
	"strings"

	"github.com/konoui/lipo/pkg/lmacho"
	"github.com/konoui/lipo/pkg/util"
)

// Info writes architectures of inputs to w.
func (l *Lipo) Info(w io.Writer) error {
	if len(l.in) == 0 {
		return errNoInput
	}

	inputs, err := openInputs(l.in)
	if err != nil {
		return err
	}
	defer close(inputs...)

	var out strings.Builder
	for _, in := range inputs {
		if in.fat == nil {
			continue
		}
		names := util.Map(in.fat.Arches, func(a Arch) string { return lmacho.PrintArch(a.CPU(), a.SubCPU()) })
		fmt.Fprintf(&out, "Architectures in the fat file: %s are: %s\n", in.path, strings.Join(names, " "))
	}
	out.WriteString(nonFatLines(inputs))

	_, err = io.WriteString(w, out.String())
	return err
}

func nonFatLines(inputs []*inputFile) string {
	var out strings.Builder
	for _, in := range inputs {
		if in.thin == nil {
			continue
		}
		fmt.Fprintf(&out, "Non-fat file: %s is architecture: %s\n",
			in.path, lmacho.ArchNameFromTypes(in.thin.CPU(), in.thin.SubCPU()))
	}
	return out.String()
}
