package lipo

import (
	"debug/macho"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/konoui/lipo/pkg/lmacho"
)

type fakeObject struct {
	cpu  lmacho.Cpu
	size uint64
	typ  macho.Type
}

func (f *fakeObject) CPU() lmacho.Cpu                   { return f.cpu }
func (f *fakeObject) SubCPU() lmacho.SubCpu             { return 0 }
func (f *fakeObject) Size() uint64                      { return f.size }
func (f *fakeObject) Align() uint32                     { return 12 }
func (f *fakeObject) Type() macho.Type                  { return f.typ }
func (f *fakeObject) CPUString() string                 { return lmacho.ToCpuString(f.cpu, 0) }
func (f *fakeObject) Read([]byte) (int, error)          { return 0, io.EOF }
func (f *fakeObject) ReadAt([]byte, int64) (int, error) { return 0, io.EOF }

func thinArch(name string, cpu lmacho.Cpu, size uint64, typ macho.Type) Arch {
	return &arch{Object: &fakeObject{cpu: cpu, size: size, typ: typ}, name: name, Closer: &nopCloser{}}
}

const gb = uint64(1 << 30)

func TestAutoFat64(t *testing.T) {
	tests := []struct {
		name   string
		arches []Arch
		want   bool
	}{
		{
			name: "small files",
			arches: []Arch{
				thinArch("a", lmacho.TypeX86_64, 1024, macho.TypeDylib),
				thinArch("b", lmacho.TypeArm64, 1024, macho.TypeDylib),
			},
			want: false,
		},
		{
			name: "the last offset exceeds 4GB without executables",
			arches: []Arch{
				thinArch("a", lmacho.TypeX86_64, 3*gb, macho.TypeDylib),
				thinArch("b", lmacho.TypeI386, 2*gb, macho.TypeDylib),
				thinArch("c", lmacho.TypeArm64, 1024, macho.TypeDylib),
			},
			want: true,
		},
		{
			name: "the size of the last file is not counted",
			arches: []Arch{
				thinArch("a", lmacho.TypeX86_64, 3*gb, macho.TypeDylib),
				thinArch("b", lmacho.TypeArm64, 3*gb, macho.TypeDylib),
			},
			want: false,
		},
		{
			name: "the kernel does not support fat64 for executables",
			arches: []Arch{
				thinArch("a", lmacho.TypeX86_64, 3*gb, macho.TypeDylib),
				thinArch("b", lmacho.TypeI386, 2*gb, macho.TypeExec),
				thinArch("c", lmacho.TypeArm64, 1024, macho.TypeDylib),
			},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := autoFat64(tt.arches); got != tt.want {
				t.Errorf("want: %v, got: %v", tt.want, got)
			}
		})
	}
}

func TestCheckFileSize(t *testing.T) {
	small := thinArch("small", lmacho.TypeX86_64, 1024, macho.TypeExec)
	huge := thinArch("huge", lmacho.TypeArm64, 5*gb, macho.TypeExec)

	if err := checkFileSize(small, false); err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	err := checkFileSize(huge, false)
	want := "file too large to be in a fat file because the size field in struct fat_arch is only 32-bits and the size (5368709120) of huge exceeds that"
	if err == nil || err.Error() != want {
		t.Fatalf("\nwant: %s\ngot:  %v", want, err)
	}

	if err := checkFileSize(huge, true); err != nil {
		t.Errorf("unexpected error with fat64: %v", err)
	}
}

func TestWriteAtomic_RemoveTempOnError(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	err := writeAtomic(out, 0755, func(w io.Writer) error {
		_, _ = w.Write([]byte("partial"))
		return errors.New("boom")
	})
	if err == nil {
		t.Fatal("want an error but got nil")
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "tmp-lipo-out") || e.Name() == "out" {
			t.Errorf("file is left: %s", e.Name())
		}
	}
}
