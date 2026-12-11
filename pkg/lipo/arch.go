package lipo

import (
	"debug/macho"
	"io"
	"io/fs"
	"os"
	"sync"

	"github.com/konoui/lipo/pkg/lmacho"
)

type Arch interface {
	lmacho.Object
	io.Closer
	Name() string
	UpdateAlign(uint32)
}

var _ Arch = &arch{}

type arch struct {
	lmacho.Object
	io.Closer
	name         string
	updatedAlign uint32
}

func (a *arch) Name() string {
	return a.name
}

func (a *arch) Align() uint32 {
	return a.updatedAlign
}

func (a *arch) UpdateAlign(alignBit uint32) {
	a.updatedAlign = alignBit
}

// rawObject presents a file whose type is unknown but its architecture is specified by -arch.
type rawObject struct {
	*io.SectionReader
	cpu    lmacho.Cpu
	subCpu lmacho.SubCpu
}

var _ lmacho.Object = &rawObject{}

func (r *rawObject) CPU() lmacho.Cpu       { return r.cpu }
func (r *rawObject) SubCPU() lmacho.SubCpu { return r.subCpu }
func (r *rawObject) Size() uint64          { return uint64(r.SectionReader.Size()) }
func (r *rawObject) Align() uint32         { return 0 }
func (r *rawObject) Type() macho.Type      { return 0 }
func (r *rawObject) CPUString() string     { return lmacho.ToCpuString(r.cpu, r.subCpu) }

type nopCloser struct{}

func (*nopCloser) Close() error {
	return nil
}

func close[T io.Closer](arches ...T) {
	for _, a := range arches {
		a.Close()
	}
}

// sharedCloser closes the underlying closer when Close has been called n times.
// It is used when multiple arches share a single file.
type sharedCloser struct {
	mu   sync.Mutex
	c    io.Closer
	refs int
}

func newSharedClosers(c io.Closer, n int) []io.Closer {
	sc := &sharedCloser{c: c, refs: n}
	ret := make([]io.Closer, n)
	for i := range ret {
		ret[i] = &sharedCloserRef{sc: sc}
	}
	return ret
}

func (s *sharedCloser) release() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refs--
	if s.refs == 0 {
		return s.c.Close()
	}
	return nil
}

type sharedCloserRef struct {
	once sync.Once
	sc   *sharedCloser
	err  error
}

func (r *sharedCloserRef) Close() error {
	r.once.Do(func() { r.err = r.sc.release() })
	return r.err
}

// openFile opens p and returns its file info. The caller must close the file.
func openFile(p string) (*os.File, fs.FileInfo, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, info, nil
}
