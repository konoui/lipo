package cmd_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/konoui/lipo/cmd"
	"github.com/konoui/lipo/pkg/testlipo"
)

func init() {
	_ = os.MkdirAll(bm.Dir, 0740)
}

var bm = testlipo.NewBinManager(filepath.Join(testlipo.TestDir, "cmd"))

// TestExecute tests the behavior of this lipo which is not compared with apple lipo.
// See compat_test.go for the comparison with apple lipo.
func TestExecute(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		wantErrMsg   string
		wantExitCode int
	}{
		{
			name:         "-info but input not found",
			args:         []string{"not-found", "-info"},
			wantErrMsg:   "no such file or directory",
			wantExitCode: 1,
		},
		{
			name:         "-detailed_info but input not found",
			args:         []string{"not-found", "-detailed_info"},
			wantErrMsg:   "no such file or directory",
			wantExitCode: 1,
		},
		{
			name:         "usage if no inputs",
			wantErrMsg:   "-help  *required*",
			wantExitCode: 1,
		},
		{
			name:         "unknown flag",
			args:         []string{"in", "-info", "-h"},
			wantErrMsg:   "unknown flag: -h",
			wantExitCode: 1,
		},
		{
			name:         "create but no input",
			args:         []string{"-create", "-output", "out", "in", "in"},
			wantErrMsg:   "no such file or directory",
			wantExitCode: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
			if got := cmd.Execute(stdout, stderr, tt.args); got != tt.wantExitCode {
				t.Errorf("exit code want: %d, got: %d\n%s", tt.wantExitCode, got, stderr.String())
			}
			if got := stderr.String(); !strings.Contains(got, tt.wantErrMsg) {
				t.Errorf("want: %s, got: %s", tt.wantErrMsg, got)
			}
		})
	}
}

func TestExecute_InfoErrorFormat(t *testing.T) {
	for _, op := range []string{"-info", "-detailed_info"} {
		t.Run(op, func(t *testing.T) {
			stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
			code := cmd.Execute(stdout, stderr, []string{"not-found", op})
			if code != 1 {
				t.Errorf("want exit code 1, got %d", code)
			}
			want := "Error: open not-found: no such file or directory\n"
			if got := stderr.String(); got != want {
				t.Errorf("want: %q, got: %q", want, got)
			}
			if stdout.Len() != 0 {
				t.Errorf("want no output on stdout, got: %q", stdout.String())
			}
		})
	}
}

func TestExecute_NoCommand(t *testing.T) {
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	if got := cmd.Execute(stdout, stderr, []string{"in", "-output", "out"}); got != 1 {
		t.Errorf("want exit code 1, got %d", got)
	}
	want := "one of -help, -version, -create, -thin, -extract, -extract_family, -remove, -replace, -archs, -verify_arch, -info, -detailed_info must be specified\n"
	if got := stderr.String(); got != want {
		t.Errorf("want: %q, got: %q", want, got)
	}
}
