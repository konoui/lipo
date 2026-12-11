package lipo

import (
	"github.com/konoui/lipo/pkg/lmacho"
	"github.com/konoui/lipo/pkg/util"
)

// inputFile presents an input file for -archs, -info, -detailed_info and -verify_arch.
type inputFile struct {
	path string
	// fat is not nil if the input is a fat file
	fat *FatFile
	// thin is not nil if the input is not a fat file
	thin Arch
}

func openInput(p string) (*inputFile, error) {
	typ, err := inspect(p)
	if err != nil {
		return nil, err
	}
	if typ == inspectFat {
		ff, err := OpenFatFile(p)
		if err != nil {
			return nil, err
		}
		return &inputFile{path: p, fat: ff}, nil
	}

	arches, err := openArchType(&ArchInput{Bin: p}, typ)
	if err != nil {
		return nil, err
	}
	return &inputFile{path: p, thin: arches[0]}, nil
}

func (i *inputFile) Close() error {
	if i.fat != nil {
		return i.fat.Close()
	}
	return i.thin.Close()
}

// arches returns all arches of the input including hidden arches
func (i *inputFile) arches() []lmacho.Object {
	if i.fat == nil {
		return []lmacho.Object{i.thin}
	}
	return util.Map(i.fat.Arches, func(a Arch) lmacho.Object { return a })
}

func openInputs(paths []string) ([]*inputFile, error) {
	inputs := make([]*inputFile, 0, len(paths))
	for _, p := range paths {
		in, err := openInput(p)
		if err != nil {
			close(inputs...)
			return nil, err
		}
		inputs = append(inputs, in)
	}
	return inputs, nil
}
