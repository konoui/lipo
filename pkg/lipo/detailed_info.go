package lipo

import (
	"fmt"
	"io"
	"strings"

	"github.com/konoui/lipo/pkg/lmacho"
	"github.com/konoui/lipo/pkg/util"
)

// DetailedInfo writes fat headers of inputs to w.
func (l *Lipo) DetailedInfo(w io.Writer) error {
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
			fmt.Fprintf(&out, "input file %s is not a fat file\n", in.path)
			continue
		}
		writeFatHeader(&out, in)
	}
	out.WriteString(nonFatLines(inputs))

	_, err = io.WriteString(w, out.String())
	return err
}

func writeFatHeader(out *strings.Builder, in *inputFile) {
	rawArches := in.fat.raw
	hidden := len(util.Filter(rawArches, func(a *lmacho.FatArch) bool { return a.Hidden }))

	fmt.Fprintf(out, "Fat header in: %s\n", in.path)
	fmt.Fprintf(out, "fat_magic 0x%x\n", in.fat.Magic)
	fmt.Fprintf(out, "nfat_arch %d", len(rawArches)-hidden)
	if hidden > 0 {
		fmt.Fprintf(out, " (+%d hidden)", hidden)
	}
	out.WriteString("\n")

	for _, a := range rawArches {
		out.WriteString("architecture " + lmacho.PrintArch(a.CPU(), a.SubCPU()))
		if a.Hidden {
			out.WriteString(" (hidden)")
		}
		out.WriteString("\n")
		out.WriteString(lmacho.PrintCpuType(a.CPU(), a.SubCPU()))
		fmt.Fprintf(out, "    offset %d\n", a.Offset())
		fmt.Fprintf(out, "    size %d\n", a.Size())
		fmt.Fprintf(out, "    align 2^%d (%d)\n", a.Align(), 1<<a.Align())
	}
}
