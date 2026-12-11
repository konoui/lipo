//go:build !darwin && !linux

package lipo

import (
	"io/fs"
	"time"
)

// accessTime is not supported since it is not portable.
func accessTime(fs.FileInfo) (time.Time, bool) {
	return time.Time{}, false
}
