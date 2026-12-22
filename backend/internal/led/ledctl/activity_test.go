package ledctl

import (
	"os"
	"path/filepath"
	"testing"
)

func TestActivityReaderFollowsReplacement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "stat")
	if err := os.WriteFile(path, []byte("1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	reader := activityReader{file: old, path: path}
	defer reader.close()
	var buf [64]byte
	if got, ok := reader.value(buf[:]); !ok || got != 1 {
		t.Fatalf("original counter = %d, ok = %v", got, ok)
	}

	tmp := filepath.Join(dir, "new")
	if err := os.WriteFile(tmp, []byte("2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
	reader.refresh(path)
	if reader.file != nil {
		t.Fatal("reader retained the replaced descriptor")
	}
	if got, ok := reader.value(buf[:]); !ok || got != 2 {
		t.Fatalf("replacement counter = %d, ok = %v", got, ok)
	}
}

func TestDiskActivitySamples(t *testing.T) {
	var sample activitySample
	for _, tc := range []struct {
		stat           string
		valid, changed bool
	}{
		{" 0 0 0 0 0", true, false},
		{"0 1 2 3 0 4 5 6", true, false},
		{"\t1  1  2  3  0 4", true, true},
		{"1 1 2 3 0", true, false},
		{"1 1 2 3 18446744073709551615", true, true},
		{"1 1 2 3 18446744073709551616", false, false},
		{"1 1 2 3", false, false},
		{"invalid 1 2 3 0", false, false},
		{"1 1 2 3 18446744073709551615", true, false},
		{"1 1 2 3 0", true, true},
	} {
		a, b, ok := diskCounts([]byte(tc.stat))
		if ok != tc.valid || ok && sample.changed(a, b) != tc.changed {
			t.Fatalf("unexpected activity for %q: a=%d b=%d valid=%v", tc.stat, a, b, ok)
		}
	}
}

func TestActivityLineBoundaries(t *testing.T) {
	var buf [8]byte
	dir := t.TempDir()
	path := filepath.Join(dir, "stat")
	reader := activityReader{path: path}
	defer reader.close()
	for _, tc := range []struct {
		text  string
		value uint64
		ok    bool
	}{{" 42\n0\n", 42, true}, {"18446744073709551615\n", ^uint64(0), true}, {"3", 0, false}, {"", 0, false}, {"bad\n", 0, false}} {
		if err := os.WriteFile(path, []byte(tc.text), 0o600); err != nil {
			t.Fatal(err)
		}
		if n, ok := reader.value(buf[:]); ok != tc.ok || n != tc.value {
			t.Errorf("%q: got %d, %v", tc.text, n, ok)
		}
	}
}

func BenchmarkDiskActivity(b *testing.B) {
	line := []byte("     3197     1310   772069     3318  1985389   211598 75093206  1723038        0   678862  1875628")
	var s activitySample
	for b.Loop() {
		r, w, ok := diskCounts(line)
		if !ok || s.changed(r, w) {
			b.Fatal("unstable counter")
		}
	}
}
