//go:build !linux

package aptrepo

import (
	"os"
	"time"
)

func checkedAt(path string) (time.Time, bool) {
	fi, err := os.Stat(path)
	if err != nil {
		return time.Time{}, false
	}
	return fi.ModTime(), true
}
