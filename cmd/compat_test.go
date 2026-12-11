package cmd_test

import (
	"bytes"
	"debug/macho"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/konoui/lipo/cmd"
	"github.com/konoui/lipo/pkg/testlipo"
)

// These tests run apple lipo and this lipo with the same arguments and compare
// exit codes, stdout, error messages, output files and their metadata.

const outToken = "@out"

type compatCase struct {
	name string
	args []string
	// compare modification time of the output file
	checkMTime bool
}

type fixtures map[string]string

func run(t *testing.T, name string, args ...string) {
	t.Helper()
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
}

func newFixtures(t *testing.T) fixtures {
	t.Helper()
	if _, err := exec.LookPath("ar"); err != nil {
		t.Skipf("skip since ar is not found: %v", err)
	}
	p := testlipo.Setup(t, bm, []string{"arm64", "x86_64"})
	dir := t.TempDir()
	f := fixtures{}
	path := func(name string) string {
		v := filepath.Join(dir, name)
		f[name] = v
		return v
	}

	f["arm64"] = p.Bin(t, "arm64")
	f["x86_64"] = p.Bin(t, "x86_64")
	f["arm64e"] = p.NewArchBin(t, "arm64e")
	f["armv7k"] = p.NewArchBin(t, "armv7k")
	f["dylib_arm64"] = p.NewArchBin(t, "dylib_arm64")
	f["obj_arm64"] = p.NewArchObj(t, "arm64")

	// capabilities bits
	testlipo.PatchMachHeader(t, f["arm64"], path("arm64e_ptrauth"), 0x0100000c, 0x80000002, macho.TypeExec)
	testlipo.PatchMachHeader(t, f["x86_64"], path("x86_64_lib64"), 0x01000007, 0x80000003, macho.TypeExec)

	// fat files
	run(t, "lipo", "-create", "-output", path("fat"), f["x86_64"], f["arm64"])
	run(t, "lipo", "-create", "-output", path("fat3"), f["arm64e"], f["arm64"], f["x86_64"])
	run(t, "lipo", "-create", "-output", path("fat64"), "-fat64", f["x86_64"], f["arm64"], f["arm64e"])
	run(t, "lipo", "-create", "-output", path("fat_dylib"), f["x86_64"], f["dylib_arm64"], f["armv7k"])
	run(t, "lipo", "-create", "-output", path("fat_caps"), f["x86_64_lib64"], f["arm64e_ptrauth"])

	// inputs with special permissions
	run(t, "cp", f["fat"], path("fat_setuid"))
	if err := os.Chmod(f["fat_setuid"], 0755|os.ModeSetuid); err != nil {
		t.Fatal(err)
	}
	run(t, "cp", f["x86_64"], path("x86_64_0777"))
	if err := os.Chmod(f["x86_64_0777"], 0777); err != nil {
		t.Fatal(err)
	}

	// archives
	f["lib_arm64"] = "../pkg/ar/testdata/arm64-func12.a"
	f["lib_amd64"] = "../pkg/ar/testdata/amd64-func12.a"
	if err := os.WriteFile(path("notes.txt"), []byte("hello\n"), 0644); err != nil {
		t.Fatal(err)
	}
	run(t, "ar", "rc", path("lib_mixed.a"), "../pkg/ar/testdata/arm64-func1.o", f["notes.txt"])
	run(t, "ar", "rc", path("lib_text.a"), f["notes.txt"])
	run(t, "ar", "rcS", path("lib_fat_member.a"), "../pkg/ar/testdata/arm64-func1.o", "../pkg/ar/testdata/fat-arm64-amd64-func1")

	// unknown file type
	if err := os.WriteFile(path("blob"), []byte("this is not a mach-o file\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// malformed fat files
	x86, arm := uint32(0x01000007), uint32(0x0100000c)
	testlipo.WriteRawFat(t, path("broken_hdr"), 100, nil, 64)
	testlipo.WriteRawFat(t, path("broken_size"), 2, [][5]uint32{{x86, 3, 0x1000, 0x100000, 12}, {arm, 0, 0x4000, 16, 14}}, 0x4000+16)
	testlipo.WriteRawFat(t, path("broken_align"), 2, [][5]uint32{{x86, 3, 0x1000, 16, 16}, {arm, 0, 0x4000, 16, 14}}, 0x4000+16)
	testlipo.WriteRawFat(t, path("broken_offset"), 2, [][5]uint32{{x86, 3, 0x1001, 16, 12}, {arm, 0, 0x4000, 16, 14}}, 0x4000+16)
	testlipo.WriteRawFat(t, path("broken_dup"), 2, [][5]uint32{{x86, 3, 0x1000, 16, 12}, {x86, 3, 0x4000, 16, 14}}, 0x4000+16)

	// architectures which only apple lipo has supported
	for name, v := range map[string][2]uint32{
		"i486":        {7, 4},
		"pentium":     {7, 5},
		"pentpro":     {7, 22},
		"pentium4":    {7, 10},
		"ppc":         {18, 0},
		"ppc970-64":   {0x01000012, 100},
		"veo2":        {255, 2},
		"hppa7100LC":  {11, 1},
		"m68030":      {6, 3},
		"m88k_88110":  {13, 2},
		"armv5":       {12, 7},
		"xscale":      {12, 8},
		"armv8m.base": {12, 18},
		"arm64v8":     {0x0100000c, 1},
		"unknown":     {99, 3},
	} {
		testlipo.PatchMachHeader(t, f["arm64"], path("thin_"+name), v[0], v[1], macho.TypeExec)
	}
	run(t, "lipo", "-create", "-output", path("fat_many"),
		f["thin_i486"], f["thin_pentpro"], f["thin_ppc"], f["thin_ppc970-64"], f["thin_veo2"],
		f["thin_hppa7100LC"], f["thin_m68030"], f["thin_m88k_88110"], f["thin_armv5"],
		f["thin_xscale"], f["thin_arm64v8"], f["thin_unknown"])

	return f
}

func (f fixtures) resolve(t *testing.T, args []string, out string) []string {
	t.Helper()
	ret := make([]string, 0, len(args))
	for _, a := range args {
		switch {
		case a == outToken:
			ret = append(ret, out)
		case strings.HasPrefix(a, "@"):
			v, ok := f[a[1:]]
			if !ok {
				t.Fatalf("unknown fixture: %s", a)
			}
			ret = append(ret, v)
		default:
			ret = append(ret, a)
		}
	}
	return ret
}

func trimLines(s string) string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.Join(lines, "\n")
}

func runCompat(t *testing.T, f fixtures, tc compatCase) {
	t.Helper()
	dir := t.TempDir()
	wantOut, gotOut := filepath.Join(dir, "want"), filepath.Join(dir, "got")

	appleCmd := exec.Command("lipo", f.resolve(t, tc.args, wantOut)...)
	wantStdout, wantStderr := &bytes.Buffer{}, &bytes.Buffer{}
	appleCmd.Stdout, appleCmd.Stderr = wantStdout, wantStderr
	_ = appleCmd.Run()
	wantCode := appleCmd.ProcessState.ExitCode()

	gotStdout, gotStderr := &bytes.Buffer{}, &bytes.Buffer{}
	gotCode := cmd.Execute(gotStdout, gotStderr, f.resolve(t, tc.args, gotOut))

	if (wantCode == 0) != (gotCode == 0) {
		t.Fatalf("exit code want: %d, got: %d\napple stderr: %s\nmy stderr: %s",
			wantCode, gotCode, wantStderr.String(), gotStderr.String())
	}

	if wantCode != 0 {
		if wantStderr.Len() == 0 {
			if gotStderr.Len() != 0 {
				t.Errorf("want no error message, got: %s", gotStderr.String())
			}
			return
		}
		msg := strings.TrimSpace(strings.TrimPrefix(gotStderr.String(), "Error: "))
		// typos in apple lipo messages are not reproduced
		want := strings.ReplaceAll(wantStderr.String(), "specifed", "specified")
		if msg == "" || !strings.Contains(want, msg) {
			t.Errorf("error message mismatch\napple: %s\nmy:    %s", wantStderr.String(), msg)
		}
		return
	}

	if w, g := trimLines(wantStdout.String()), trimLines(gotStdout.String()); w != g {
		t.Errorf("stdout mismatch\napple:\n%s\nmy:\n%s", w, g)
	}

	wantInfo, err := os.Stat(wantOut)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	gotInfo, err := os.Stat(gotOut)
	if err != nil {
		t.Fatalf("output file is not created: %v", err)
	}
	testlipo.DiffFile(t, wantOut, gotOut)
	if tc.checkMTime && !wantInfo.ModTime().Equal(gotInfo.ModTime()) {
		t.Errorf("mtime mismatch apple: %v, my: %v", wantInfo.ModTime(), gotInfo.ModTime())
	}
}

func TestCompatWithAppleLipo(t *testing.T) {
	f := newFixtures(t)
	// make the mtime of inputs distinguishable from the current time
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, k := range []string{"fat", "fat64"} {
		if err := os.Chtimes(f[k], old, old); err != nil {
			t.Fatal(err)
		}
	}

	tests := []compatCase{
		// basic operations
		{name: "create", args: []string{"-create", "-output", outToken, "@arm64", "@x86_64"}},
		{name: "create with short flags", args: []string{"-c", "-o", outToken, "@arm64", "-a", "x86_64", "@x86_64"}},
		{name: "create with arch", args: []string{"-create", "-output", outToken, "@arm64", "-arch", "x86_64", "@x86_64"}},
		{name: "create with segalign", args: []string{"-create", "-output", outToken, "@arm64", "@x86_64", "-segalign", "x86_64", "2"}},
		{name: "create with segalign and hideARM64", args: []string{"-create", "-output", outToken, "@armv7k", "@arm64", "@x86_64", "-segalign", "arm64", "1", "-hideARM64"}},
		{name: "create with fat64", args: []string{"-create", "-output", outToken, "@arm64", "@x86_64", "-fat64"}},
		{name: "thin", args: []string{"-thin", "x86_64", "-output", outToken, "@fat"}},
		{name: "remove", args: []string{"-remove", "x86_64", "-output", outToken, "@fat"}},
		{name: "remove two arches from 3 arches", args: []string{"-remove", "x86_64", "-remove", "arm64", "-output", outToken, "@fat3"}},
		{name: "extract", args: []string{"-extract", "x86_64", "-extract", "arm64", "-output", outToken, "@fat"}},
		{name: "extract_family with extract", args: []string{"-extract", "x86_64", "-extract_family", "arm64", "-output", outToken, "@fat"}},
		{name: "replace", args: []string{"-replace", "arm64", "@arm64", "-replace", "x86_64", "@x86_64", "-output", outToken, "@fat"}},
		{name: "archs", args: []string{"-archs", "@fat"}},
		{name: "verify_arch", args: []string{"@fat", "-verify_arch", "arm64", "x86_64"}},
		{name: "verify_arch not contains", args: []string{"@fat", "-verify_arch", "arm64", "x86_64", "arm64e"}},
		{name: "info", args: []string{"@fat", "@arm64", "@arm64", "-info"}},
		{name: "detailed_info", args: []string{"@fat", "@fat", "-detailed_info"}},
		{name: "detailed_info but not fat", args: []string{"@fat", "@arm64", "-detailed_info"}},
		// A1: fat64 inputs keep fat64
		{name: "A1 remove from fat64", args: []string{"@fat64", "-remove", "arm64e", "-output", outToken}},
		{name: "A1 extract from fat64", args: []string{"@fat64", "-extract", "arm64", "-extract", "x86_64", "-output", outToken}},
		{name: "A1 extract_family from fat64", args: []string{"@fat64", "-extract_family", "arm64", "-output", outToken}},
		{name: "A1 replace in fat64", args: []string{"@fat64", "-replace", "arm64", "@arm64", "-output", outToken}},
		// A2: hideARM64 requires MH_EXECUTE for all slices
		{name: "A2 remove hideARM64 with dylib in fat", args: []string{"@fat_dylib", "-remove", "x86_64", "-hideARM64", "-output", outToken}},
		{name: "A2 create hideARM64 with dylib", args: []string{"-create", "@armv7k", "@dylib_arm64", "-hideARM64", "-output", outToken}},
		{name: "A2 create hideARM64 with object", args: []string{"-create", "@armv7k", "@obj_arm64", "-hideARM64", "-output", outToken}},
		{name: "A2 create hideARM64 with executables", args: []string{"-create", "@armv7k", "@arm64", "-hideARM64", "-output", outToken}},
		// A3: an archive for replacement is aligned to 2^2
		{name: "A3 replace with archive", args: []string{"@fat", "-replace", "arm64", "@lib_arm64", "-output", outToken}},
		// A4: -thin keeps the modification time
		{name: "A4 thin keeps mtime", args: []string{"@fat", "-thin", "arm64", "-output", outToken}, checkMTime: true},
		// the permission of the output is the mode of the input applied with umask
		{name: "perm thin from setuid fat", args: []string{"@fat_setuid", "-thin", "arm64", "-output", outToken}},
		{name: "perm remove from setuid fat", args: []string{"@fat_setuid", "-remove", "x86_64", "-output", outToken}},
		{name: "perm create with 0777 input", args: []string{"-create", "@arm64", "@x86_64_0777", "-output", outToken}},
		// A5, A6: detailed_info
		{name: "A5 detailed_info capabilities", args: []string{"@fat_caps", "-detailed_info"}},
		{name: "A6 detailed_info thin then fat", args: []string{"@x86_64", "@fat", "-detailed_info"}},
		{name: "A6 detailed_info archive then fat", args: []string{"@lib_arm64", "@fat", "@arm64", "-detailed_info"}},
		// B1, B2: validation of arch flags
		{name: "B1 extract_family not found", args: []string{"@fat", "-extract_family", "arm64", "-extract_family", "armv7", "-output", outToken}},
		{name: "B1 extract not found", args: []string{"@fat", "-extract", "arm64", "-extract", "armv7", "-output", outToken}},
		{name: "B2 extract specified twice", args: []string{"@fat", "-extract", "arm64", "-extract", "arm64", "-output", outToken}},
		{name: "B2 remove specified twice", args: []string{"@fat64", "-remove", "arm64", "-remove", "arm64", "-output", outToken}},
		{name: "B2 replace specified twice", args: []string{"@fat", "-replace", "arm64", "@arm64", "-replace", "arm64", "@arm64", "-output", outToken}},
		{name: "B2 remove all", args: []string{"@fat", "-remove", "arm64", "-remove", "x86_64", "-output", outToken}},
		// B3: replacement must be thin
		{name: "B3 replace with fat", args: []string{"@fat", "-replace", "arm64", "@fat", "-output", outToken}},
		{name: "B3 replace arch mismatch", args: []string{"@fat", "-replace", "arm64", "@x86_64", "-output", outToken}},
		// B4: malformed fat files
		{name: "B4 fat_arch structs past the end", args: []string{"@broken_hdr", "-archs"}},
		{name: "B4 slice past the end", args: []string{"@broken_size", "-archs"}},
		{name: "B4 align too large", args: []string{"@broken_align", "-archs"}},
		{name: "B4 offset not aligned", args: []string{"@broken_offset", "-archs"}},
		{name: "B4 duplicated arch in fat", args: []string{"@broken_dup", "-archs"}},
		// B5: -arch for fat and archive inputs
		{name: "B5 -arch for fat input", args: []string{"-create", "-arch", "x86_64", "@fat", "-output", outToken}},
		{name: "B5 -arch mismatch for archive", args: []string{"-create", "-arch", "x86_64", "@lib_arm64", "-output", outToken}},
		{name: "B5 -arch for archive without mach-o", args: []string{"-create", "-arch", "arm64", "@lib_text.a", "@x86_64", "-output", outToken}},
		{name: "B5 archive without mach-o", args: []string{"-create", "@lib_text.a", "@x86_64", "-output", outToken}},
		// C1, C2: -arch checks only cputype, and accepts unknown files
		{name: "C1 -arch arm64 for arm64e", args: []string{"-create", "-arch", "arm64", "@arm64e", "@x86_64", "-output", outToken}},
		{name: "C1 -arch mismatch cputype", args: []string{"-create", "-arch", "x86_64", "@arm64", "-output", outToken}},
		{name: "C2 -arch for unknown file", args: []string{"-create", "-arch", "arm64", "@blob", "@x86_64", "-output", outToken}},
		{name: "C2 replace with unknown file", args: []string{"@fat", "-replace", "arm64", "@blob", "-output", outToken}},
		// C3: archive members
		{name: "C3 archive with non mach-o member", args: []string{"@lib_mixed.a", "-info"}},
		{name: "C3 create with archive with non mach-o member", args: []string{"-create", "@lib_mixed.a", "@x86_64", "-output", outToken}},
		{name: "C3 archive with fat member", args: []string{"@lib_fat_member.a", "-info"}},
		// C4: architecture names
		{name: "C4 create many arches", args: []string{"-create", "@thin_i486", "@thin_pentpro", "@thin_ppc", "@thin_ppc970-64", "@thin_veo2", "@thin_hppa7100LC", "@thin_m68030", "@thin_m88k_88110", "@thin_armv5", "@thin_xscale", "@thin_arm64v8", "@thin_unknown", "-output", outToken}},
		{name: "C4 archs", args: []string{"@fat_many", "-archs"}},
		{name: "C4 info", args: []string{"@fat_many", "@thin_pentium4", "@thin_unknown", "@thin_armv5", "-info"}},
		{name: "C4 detailed_info", args: []string{"@fat_many", "@thin_unknown", "-detailed_info"}},
		{name: "C4 extract alias i686", args: []string{"@fat_many", "-extract", "i686", "-extract", "ppc970-64", "-output", outToken}},
		{name: "C4 thin xscale", args: []string{"@fat_many", "-thin", "xscale", "-output", outToken}},
		{name: "C4 remove veo", args: []string{"@fat_many", "-remove", "veo", "-output", outToken}},
		{name: "C4 extract_family ppc", args: []string{"@fat_many", "-extract_family", "ppc", "-output", outToken}},
		{name: "C4 verify_arch", args: []string{"@fat_many", "-verify_arch", "i686", "arm64v8"}},
		{name: "C4 segalign alias", args: []string{"-create", "@thin_pentpro", "@thin_ppc", "-segalign", "i686", "4", "-output", outToken}},
		{name: "C4 create with armv8m.base", args: []string{"-create", "@thin_armv8m.base", "@x86_64", "-output", outToken}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runCompat(t, f, tt)
		})
	}
}
