package lipo_test

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/konoui/lipo/pkg/lipo"
	"github.com/konoui/lipo/pkg/lmacho"
	"github.com/konoui/lipo/pkg/testlipo"
)

const (
	archiveArm64 = "../ar/testdata/arm64-func12.a"
	archiveAmd64 = "../ar/testdata/amd64-func12.a"
)

func countOpenFDs(t *testing.T) int {
	t.Helper()
	n := 0
	for fd := 0; fd < 4096; fd++ {
		var st syscall.Stat_t
		if err := syscall.Fstat(fd, &st); err == nil {
			n++
		}
	}
	return n
}

func TestOpenArches_NoFDLeak(t *testing.T) {
	// fat: x86_64, arm64e / archive: arm64 / thin: armv7k
	p := testlipo.Setup(t, bm, []string{"x86_64", "arm64e"})
	thin := p.NewArchBin(t, "armv7k")

	t.Run("close all arches", func(t *testing.T) {
		before := countOpenFDs(t)
		arches, err := lipo.OpenArches([]*lipo.ArchInput{
			{Bin: p.FatBin}, {Bin: archiveArm64}, {Bin: thin},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(arches) != 4 {
			t.Fatalf("want 4 arches, got %d", len(arches))
		}
		for _, a := range arches {
			if err := a.Close(); err != nil {
				t.Fatal(err)
			}
		}
		// closing twice must not close an unrelated file descriptor
		for _, a := range arches {
			_ = a.Close()
		}
		if after := countOpenFDs(t); after > before {
			t.Errorf("file descriptors leaked: before %d, after %d", before, after)
		}
	})

	t.Run("an error occurs after opening some inputs", func(t *testing.T) {
		before := countOpenFDs(t)
		_, err := lipo.OpenArches([]*lipo.ArchInput{
			{Bin: p.FatBin}, {Bin: archiveArm64}, {Bin: thin}, {Bin: "not-found"},
		})
		if err == nil {
			t.Fatal("want an error but got nil")
		}
		if after := countOpenFDs(t); after > before {
			t.Errorf("file descriptors leaked: before %d, after %d", before, after)
		}
	})

	t.Run("duplicated architectures", func(t *testing.T) {
		before := countOpenFDs(t)
		_, err := lipo.OpenArches([]*lipo.ArchInput{
			{Bin: p.FatBin}, {Bin: archiveArm64}, {Bin: p.Bin(t, "x86_64")},
		})
		if err == nil {
			t.Fatal("want an error but got nil")
		}
		if after := countOpenFDs(t); after > before {
			t.Errorf("file descriptors leaked: before %d, after %d", before, after)
		}
	})

	t.Run("create from fat and archive", func(t *testing.T) {
		before := countOpenFDs(t)
		out := filepath.Join(t.TempDir(), "out")
		l := lipo.New(lipo.WithInputs(p.FatBin, archiveAmd64), lipo.WithOutput(out))
		// x86_64 is duplicated, but files must be closed anyway
		if err := l.Create(); err == nil {
			t.Fatal("want an error but got nil")
		}
		l = lipo.New(lipo.WithInputs(p.FatBin, archiveArm64, thin), lipo.WithOutput(out))
		if err := l.Create(); err != nil {
			t.Fatal(err)
		}
		if after := countOpenFDs(t); after > before {
			t.Errorf("file descriptors leaked: before %d, after %d", before, after)
		}
	})
}

// writeBrokenFat writes a fat file whose x86_64 arch exceeds the end of the file.
func writeBrokenFat(t *testing.T, path string) {
	t.Helper()
	testlipo.WriteRawFat(t, path, 2, [][5]uint32{
		{uint32(lmacho.TypeX86_64), lmacho.SubTypeX86_64All, 0x1000, 1 << 20, 12},
		{uint32(lmacho.TypeArm64), lmacho.SubTypeArm64All, 0x4000, 16, 14},
	}, 0x4000+16)
}

func TestLipo_NoTempFileOnError(t *testing.T) {
	assertNoOutput := func(t *testing.T, dir, out string) {
		t.Helper()
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "tmp-lipo-out") {
				t.Errorf("temporary file is left: %s", e.Name())
			}
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Errorf("output file should not exist: %v", err)
		}
	}

	t.Run("remove", func(t *testing.T) {
		dir := t.TempDir()
		in, out := filepath.Join(dir, "broken"), filepath.Join(dir, "out")
		writeBrokenFat(t, in)
		err := lipo.New(lipo.WithInputs(in), lipo.WithOutput(out)).Remove("arm64")
		if err == nil {
			t.Fatal("want an error but got nil")
		}
		assertNoOutput(t, dir, out)
	})

	t.Run("thin", func(t *testing.T) {
		dir := t.TempDir()
		in, out := filepath.Join(dir, "broken"), filepath.Join(dir, "out")
		writeBrokenFat(t, in)
		err := lipo.New(lipo.WithInputs(in), lipo.WithOutput(out)).Thin("x86_64")
		if err == nil {
			t.Fatal("want an error but got nil")
		}
		assertNoOutput(t, dir, out)
	})
}

func TestLipo_CreateArchiveWithSegAlign(t *testing.T) {
	segAligns := []*lipo.SegAlignInput{{Arch: "arm64", AlignHex: "0x10"}, {Arch: "x86_64", AlignHex: "4000"}}
	inputs := []string{archiveArm64, archiveAmd64}

	dir := t.TempDir()
	got, want := filepath.Join(dir, "got"), filepath.Join(dir, "want")

	l := lipo.New(lipo.WithInputs(inputs...), lipo.WithOutput(got), lipo.WithSegAlign(segAligns...))
	if err := l.Create(); err != nil {
		t.Fatal(err)
	}

	tl := testlipo.NewLipoBin(t, testSegAlignOpt(segAligns))
	tl.Create(t, want, inputs...)
	testlipo.DiffFile(t, want, got)

	ff, err := lipo.OpenFatFile(got)
	if err != nil {
		t.Fatal(err)
	}
	defer ff.Close()
	wantAligns := map[string]uint32{"arm64": 4, "x86_64": 14}
	for _, a := range ff.Arches {
		if a.Align() != wantAligns[a.CPUString()] {
			t.Errorf("%s: want align 2^%d, got 2^%d", a.CPUString(), wantAligns[a.CPUString()], a.Align())
		}
	}

	// inputs must not be modified
	if segAligns[0].AlignHex != "0x10" {
		t.Errorf("SegAlignInput is modified: %s", segAligns[0].AlignHex)
	}
}
