package ledctl

import (
	"bytes"
	"os"
	"runtime"
	"strconv"
	"syscall"
)

// activitySample keeps both counters separately. Zero is a valid first sample.
type activitySample struct {
	a, b  uint64
	valid bool
}

func (s *activitySample) changed(a, b uint64) bool {
	changed := s.valid && (s.a != a || s.b != b)
	*s = activitySample{a, b, true}
	return changed
}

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

// line borrows buf until the next read.
func (r *activityReader) line(buf []byte) ([]byte, bool) {
	if r.file == nil {
		f, err := os.Open(r.path)
		if err != nil {
			return nil, false
		}
		r.file = f
		if !isSysfs(f) {
			// A regular file can publish each new counter by rename.
			defer r.close()
		}
	}
	// A complete sysfs line needs one pread. File.ReadAt would read again for EOF.
	n, err := syscall.Pread(int(r.file.Fd()), buf, 0)
	runtime.KeepAlive(r.file)
	if err == nil && n > 0 && n < len(buf) {
		if line, _, ok := bytes.Cut(buf[:n], []byte{'\n'}); ok {
			return bytes.Trim(line, ifs), true
		}
	}
	r.close()
	line, ok := readLine(r.path)
	return []byte(line), ok
}

func (r *activityReader) value(buf []byte) (uint64, bool) {
	line, ok := r.line(buf)
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseUint(string(line), 10, 64)
	return n, err == nil
}

// diskCounts reads completed reads and writes (fields 1 and 5 of /sys/block/*/stat).
func diskCounts(line []byte) (reads, writes uint64, ok bool) {
	i := 0
	for field := range bytes.FieldsSeq(line) {
		i++
		switch i {
		case 1:
			n, err := strconv.ParseUint(string(field), 10, 64)
			if err != nil {
				return 0, 0, false
			}
			reads = n
		case 5:
			n, err := strconv.ParseUint(string(field), 10, 64)
			return reads, n, err == nil
		}
	}
	return 0, 0, false
}

func (r *activityReader) close() {
	if r.file != nil {
		_ = r.file.Close()
		r.file = nil
	}
}
