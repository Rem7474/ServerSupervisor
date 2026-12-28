package aptrepo

import (
	"os"
	"syscall"
	"time"
)

// checkedAt is when apt last fetched or confirmed a release file: it renames
// the file into place each time, which the change time records. The
// modification time is the repository's own date, and a failed refresh leaves
// both untouched.
func checkedAt(path string) (time.Time, bool) {
	fi, err := os.Stat(path)
	if err != nil {
		return time.Time{}, false
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return time.Unix(st.Ctim.Unix()), true
	}
	return fi.ModTime(), true
}
