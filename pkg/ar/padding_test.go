package ar_test

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/konoui/lipo/pkg/ar"
)

func arHeader(name string, size int) string {
	return fmt.Sprintf("%-16s%-12s%-6s%-6s%-8s%-10d`\n", name, "0", "0", "0", "644", size)
}

// parse runs ar.NewArchive with a timeout to detect infinite loops.
func parse(t *testing.T, data string) ([]*ar.File, error) {
	t.Helper()
	type result struct {
		files []*ar.File
		err   error
	}
	done := make(chan result, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- result{err: fmt.Errorf("panic: %v", r)}
			}
		}()
		files, err := ar.NewArchive(strings.NewReader(data))
		done <- result{files, err}
	}()
	select {
	case r := <-done:
		if r.err != nil && strings.HasPrefix(r.err.Error(), "panic:") {
			t.Fatalf("NewArchive panicked: %v", r.err)
		}
		return r.files, r.err
	case <-time.After(time.Second):
		t.Fatal("NewArchive does not return")
		return nil, nil
	}
}

// members are aligned on an even byte boundary
func TestNewArchive_OddSizeMember(t *testing.T) {
	data := "!<arch>\n" +
		arHeader("a.txt", 3) + "abc" + "\n" +
		arHeader("#1/8", 8+2) + "b.txt\x00\x00\x00" + "de"
	files, err := parse(t, data)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("want 2 files, got %d", len(files))
	}
	for i, want := range [][2]string{{"a.txt", "abc"}, {"b.txt", "de"}} {
		got, _ := io.ReadAll(files[i])
		if files[i].Name != want[0] || !bytes.Equal(got, []byte(want[1])) {
			t.Errorf("file %d want: %s(%q), got: %s(%q)", i, want[0], want[1], files[i].Name, got)
		}
	}
}

func TestNewArchive_Malformed(t *testing.T) {
	tests := map[string]string{
		"negative size":               "!<arch>\n" + arHeader("a.txt", -60),
		"negative name size":          "!<arch>\n" + arHeader("#1/-5", 3) + "abc\n",
		"name size larger than size":  "!<arch>\n" + arHeader("#1/20", 3) + "abc\n",
		"member extends past the end": "!<arch>\n" + arHeader("a.txt", 100) + "abc\n",
		"name extends past the end":   "!<arch>\n" + arHeader("#1/100", 200) + "abc\n",
		"huge name size":              "!<arch>\n" + arHeader("#1/999999999999", 999999999999) + "abc\n",
	}
	for name, data := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := parse(t, data); err == nil {
				t.Error("want an error but got nil")
			}
		})
	}
}
