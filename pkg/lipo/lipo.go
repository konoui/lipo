package lipo

import (
	"debug/macho"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"time"
)

const (
	noMatchFmt         = "%s specified but fat file: %s does not contain that architecture"
	unsupportedArchFmt = "unsupported architecture: %s"
)

var (
	errNoInput = errors.New("no input files specified")
)

type Lipo struct {
	in        []string
	out       string
	segAligns []*SegAlignInput
	arches    []*ArchInput
	hideArm64 bool
	fat64     bool
}

type SegAlignInput struct {
	Arch     string
	AlignHex string
}

type ArchInput struct {
	Arch string
	Bin  string
}

type ReplaceInput = ArchInput

type Option func(l *Lipo)

func WithInputs(in ...string) Option {
	return func(l *Lipo) {
		l.in = in
	}
}

func WithOutput(out string) Option {
	return func(l *Lipo) {
		l.out = out
	}
}

func WithSegAlign(aligns ...*SegAlignInput) Option {
	return func(l *Lipo) {
		l.segAligns = aligns
	}
}

func WithArch(arches ...*ArchInput) Option {
	return func(l *Lipo) {
		l.arches = arches
	}
}

func WithHideArm64() Option {
	return func(l *Lipo) {
		l.hideArm64 = true
	}
}

func WithFat64() Option {
	return func(l *Lipo) {
		l.fat64 = true
	}
}

func New(opts ...Option) *Lipo {
	l := &Lipo{}
	for _, opt := range opts {
		if opt == nil {
			continue
		}
		opt(l)
	}
	return l
}

// createTemp creates a temporary file from file path
func createTemp(path string) (*os.File, error) {
	f, err := os.CreateTemp(filepath.Dir(path), "tmp-lipo-out")
	if err != nil {
		return nil, fmt.Errorf("can't create temporary output file: %w", err)
	}
	return f, nil
}

// writeAtomic writes data to a temporary file in the same directory as path,
// sets the permission and renames it to path.
// The temporary file is removed if any step fails.
func writeAtomic(path string, perm os.FileMode, write func(w io.Writer) error) (retErr error) {
	out, err := createTemp(path)
	if err != nil {
		return err
	}
	defer func() {
		if retErr != nil {
			out.Close()
			os.Remove(out.Name())
		}
	}()

	if err := write(out); err != nil {
		return err
	}

	if err := out.Chmod(perm); err != nil {
		return err
	}

	if err := out.Sync(); err != nil {
		return err
	}

	// close before rename
	if err := out.Close(); err != nil {
		return err
	}

	// atomic operation
	return os.Rename(out.Name(), path)
}

// autoFat64 reports whether fat64 is required for -create since the last offset exceeds 4GB.
func autoFat64(arches []Arch) bool {
	lastOffset := uint64(0)
	for i, a := range arches {
		// the kernel does not support fat64 for executables
		if a.Type() == macho.TypeExec {
			return false
		}
		if i < len(arches)-1 {
			lastOffset += a.Size()
		}
	}
	return lastOffset > math.MaxUint32
}

// openFatInput opens a fat file for operations which require a fat input.
func openFatInput(p, op string) (*FatFile, error) {
	typ, err := inspect(p)
	if err != nil {
		return nil, err
	}
	if typ != inspectFat {
		return nil, fmt.Errorf("input file (%s) must be a fat file when the -%s option is specified", p, op)
	}
	return OpenFatFile(p)
}

func validateOneInput(inputs []string) error {
	num := len(inputs)
	if num == 0 {
		return errNoInput
	} else if num != 1 {
		return fmt.Errorf("only one input file can be specified")
	}
	return nil
}

func perm(f string) (fs.FileMode, error) {
	info, err := os.Stat(f)
	if err != nil {
		return 0, err
	}
	return permOf(info), nil
}

func permOf(info fs.FileInfo) fs.FileMode {
	return info.Mode().Perm() & 07777
}

// fileTimes returns the access and modification times of info.
// The modification time is used as the access time if it is not available.
func fileTimes(info fs.FileInfo) (atime, mtime time.Time) {
	if v, ok := accessTime(info); ok {
		return v, info.ModTime()
	}
	return info.ModTime(), info.ModTime()
}
