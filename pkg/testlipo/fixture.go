package testlipo

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"os"
	"testing"
)

// PatchMachHeader copies src to dst with replacing cputype, cpusubtype and filetype of the mach header.
// src must be a little endian mach-o file.
func PatchMachHeader(t *testing.T, src, dst string, cpu, sub uint32, typ macho.Type) {
	t.Helper()
	b, err := os.ReadFile(src)
	fatalIf(t, err)
	if len(b) < 16 {
		t.Fatalf("PatchMachHeader: too small file: %s", src)
	}
	binary.LittleEndian.PutUint32(b[4:], cpu)
	binary.LittleEndian.PutUint32(b[8:], sub)
	binary.LittleEndian.PutUint32(b[12:], uint32(typ))
	fatalIf(t, os.WriteFile(dst, b, 0755))
}

// WriteRawFat writes a fat32 header with narch and arches, and truncates the file to size.
// Each arch is {cputype, cpusubtype, offset, size, align} of struct fat_arch.
// It is used to create malformed fat files.
func WriteRawFat(t *testing.T, path string, narch uint32, arches [][5]uint32, size int64) {
	t.Helper()
	buf := &bytes.Buffer{}
	fatalIf(t, binary.Write(buf, binary.BigEndian, []uint32{macho.MagicFat, narch}))
	for _, a := range arches {
		fatalIf(t, binary.Write(buf, binary.BigEndian, a))
	}
	fatalIf(t, os.WriteFile(path, buf.Bytes(), 0755))
	fatalIf(t, os.Truncate(path, size))
}
