package ledctl

import (
	"io"
	"os"
)

// activityReader keeps one sysfs counter open between ticks. Refresh checks
// for replacements under the same name when the daemon refreshes its devices.
type activityReader struct {
	path string
	file *os.File
}

func (r *activityReader) refresh(path string) {
	if r.file != nil {
		if r.path != path {
			r.close()
		} else {
			current, pathErr := os.Stat(path)
			opened, fileErr := r.file.Stat()
			if pathErr != nil || fileErr != nil || !os.SameFile(current, opened) {
				r.close()
			}
		}
	}
	r.path = path
}

func (r *activityReader) line(buf []byte) (string, bool) {
	if r.file == nil {
		f, err := os.Open(r.path)
		if err != nil {
			return "", false
		}
		r.file = f
		if !isSysfs(f) {
			// A regular file can publish each new counter by rename.
			defer r.close()
		}
	}
	n, err := r.file.ReadAt(buf, 0)
	if (err == nil || err == io.EOF) && n > 0 && n < len(buf) {
		return firstLine(string(buf[:n]))
	}
	r.close()
	return readLine(r.path)
}

func (r *activityReader) close() {
	if r.file != nil {
		_ = r.file.Close()
		r.file = nil
	}
}
