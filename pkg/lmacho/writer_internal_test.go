package lmacho

import (
	"cmp"
	"debug/macho"
	"io"
	"strings"
	"testing"
)

type fakeObject struct {
	name  string
	cpu   Cpu
	sub   SubCpu
	size  uint64
	align uint32 // 12 if zero
}

func (f *fakeObject) CPU() Cpu                          { return f.cpu }
func (f *fakeObject) SubCPU() SubCpu                    { return f.sub }
func (f *fakeObject) Size() uint64                      { return f.size }
func (f *fakeObject) Align() uint32                     { return cmp.Or(f.align, 12) }
func (f *fakeObject) Type() macho.Type                  { return macho.TypeExec }
func (f *fakeObject) CPUString() string                 { return ToCpuString(f.cpu, f.sub) }
func (f *fakeObject) Name() string                      { return f.name }
func (f *fakeObject) Read([]byte) (int, error)          { return 0, io.EOF }
func (f *fakeObject) ReadAt([]byte, int64) (int, error) { return 0, io.EOF }

// apple lipo checks the start offset of each slice for fat32, not the end of it.
func TestSortAndUpdateArches_Fat32OffsetLimit(t *testing.T) {
	const gb3 = 3 << 30

	t.Run("the last slice ends after 4GB", func(t *testing.T) {
		arches := newFatArches([]*fakeObject{
			{name: "big_x86_64", cpu: TypeX86_64, sub: SubTypeX86_64All, size: gb3},
			{name: "big_arm64", cpu: TypeArm64, sub: SubTypeArm64All, size: gb3},
		})
		if err := sortAndUpdateArches(arches, MagicFat); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("a slice starts after 4GB", func(t *testing.T) {
		arches := newFatArches([]*fakeObject{
			{name: "big_x86_64", cpu: TypeX86_64, sub: SubTypeX86_64All, size: gb3},
			{name: "big_i386", cpu: TypeI386, sub: SubTypeX86All, size: gb3},
			{name: "big_arm64", cpu: TypeArm64, sub: SubTypeArm64All, size: 16},
		})
		err := sortAndUpdateArches(arches, MagicFat)
		if err == nil {
			t.Fatal("want an error but got nil")
		}
		want := "fat file too large to be created because the offset field in struct fat_arch is only 32-bits and the offset (6442455040) for big_arm64 for architecture arm64 exceeds that"
		if err.Error() != want {
			t.Errorf("\nwant: %s\ngot:  %s", want, err.Error())
		}
	})

	t.Run("fat64", func(t *testing.T) {
		arches := newFatArches([]*fakeObject{
			{name: "big_x86_64", cpu: TypeX86_64, sub: SubTypeX86_64All, size: gb3},
			{name: "big_i386", cpu: TypeI386, sub: SubTypeX86All, size: gb3},
			{name: "big_arm64", cpu: TypeArm64, sub: SubTypeArm64All, size: 16},
		})
		if err := sortAndUpdateArches(arches, MagicFat64); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("a slice larger than 4GB in fat32", func(t *testing.T) {
		arches := newFatArches([]*fakeObject{
			{name: "huge_arm64", cpu: TypeArm64, sub: SubTypeArm64All, size: 5 << 30},
		})
		err := sortAndUpdateArches(arches, MagicFat)
		if err == nil || !strings.Contains(err.Error(), "huge_arm64") {
			t.Fatalf("want an error for the size of huge_arm64, got: %v", err)
		}
	})
}

func TestCheckMaxAlignBit_Message(t *testing.T) {
	err := checkMaxAlignBit([]*fakeObject{{cpu: TypeArm64, sub: SubTypeArm64All, align: 16}})
	want := "align (2^16) too large of fat file (cputype (16777228) cpusubtype (0)) (maximum 2^15)"
	if err == nil || err.Error() != want {
		t.Errorf("\nwant: %s\ngot:  %v", want, err)
	}
}

// the capability bits of cpusubtype are ignored to find the same architectures
func TestHasDuplicatesErr_IgnoreCapabilityBits(t *testing.T) {
	err := hasDuplicatesErr([]*fakeObject{
		{cpu: TypeX86_64, sub: SubTypeX86_64All},
		{cpu: TypeX86_64, sub: SubTypeX86_64All | SubTypeLib64},
	})
	if err == nil {
		t.Fatal("want a duplicate error but got nil")
	}
}
