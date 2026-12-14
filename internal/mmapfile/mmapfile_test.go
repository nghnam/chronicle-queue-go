package mmapfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

var page = int64(os.Getpagesize())

func openT(t *testing.T, p string, maxSize, chunkSize int64, readOnly bool) *File {
	t.Helper()
	f, err := Open(p, maxSize, chunkSize, readOnly)
	if err != nil {
		t.Fatalf("Open(%q): %v", p, err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func fileSize(t *testing.T, p string) int64 {
	t.Helper()
	st, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return st.Size()
}

func TestOpenCreatesChunk(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.cqg")
	f := openT(t, p, 16*page, 4*page, false)
	if got := f.Length(); got != 4*page {
		t.Errorf("Length() = %d, want %d", got, 4*page)
	}
	if got := fileSize(t, p); got != 4*page {
		t.Errorf("file size = %d, want %d", got, 4*page)
	}
	if got := int64(len(f.Bytes())); got != 16*page {
		t.Errorf("len(Bytes()) = %d, want %d", got, 16*page)
	}
}

func TestEnsureLengthGrowsByChunk(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.cqg")
	f := openT(t, p, 16*page, 4*page, false)
	if err := f.EnsureLength(4*page + 1); err != nil {
		t.Fatal(err)
	}
	if got := f.Length(); got != 8*page {
		t.Errorf("Length() = %d, want %d", got, 8*page)
	}
	if got := fileSize(t, p); got != 8*page {
		t.Errorf("file size = %d, want %d", got, 8*page)
	}
	if err := f.EnsureLength(3 * page); err != nil {
		t.Fatal(err)
	}
	if got := f.Length(); got != 8*page {
		t.Errorf("Length() after smaller EnsureLength = %d, want %d", got, 8*page)
	}
	if err := f.EnsureLength(16*page + 1); !errors.Is(err, ErrFull) {
		t.Errorf("EnsureLength past max = %v, want ErrFull", err)
	}
}

func TestSharedMappingSeesWrites(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.cqg")
	a := openT(t, p, 16*page, 4*page, false)
	b := openT(t, p, 16*page, 4*page, false)
	copy(a.Bytes()[200:], "shared")
	if got := string(b.Bytes()[200:206]); got != "shared" {
		t.Errorf("second mapping read %q, want %q", got, "shared")
	}
}

func TestReopenReadOnly(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.cqg")
	w, err := Open(p, 16*page, 4*page, false)
	if err != nil {
		t.Fatal(err)
	}
	copy(w.Bytes()[100:], "hello")
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	r := openT(t, p, 16*page, 4*page, true)
	if got := string(r.Bytes()[100:105]); got != "hello" {
		t.Errorf("read %q, want %q", got, "hello")
	}
	if err := r.EnsureLength(8 * page); !errors.Is(err, ErrReadOnly) {
		t.Errorf("EnsureLength on read-only = %v, want ErrReadOnly", err)
	}
}

func TestOpenExistingKeepsLength(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.cqg")
	w, err := Open(p, 16*page, 4*page, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.EnsureLength(12 * page); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	f := openT(t, p, 16*page, 4*page, false)
	if got := f.Length(); got != 12*page {
		t.Errorf("Length() = %d, want %d", got, 12*page)
	}
}

func TestReadableRefreshesLength(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.cqg")
	w := openT(t, p, 16*page, 4*page, false)
	r := openT(t, p, 16*page, 4*page, true)
	if r.Readable(6*page, 8) {
		t.Fatal("Readable before growth = true, want false")
	}
	if err := w.EnsureLength(6*page + 8); err != nil {
		t.Fatal(err)
	}
	if !r.Readable(6*page, 8) {
		t.Fatal("Readable after growth = false, want true")
	}
}

func TestOpenRejects(t *testing.T) {
	dir := t.TempDir()
	if _, err := Open(filepath.Join(dir, "missing.cqg"), 16*page, 4*page, true); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("read-only open of missing file = %v, want fs.ErrNotExist", err)
	}
	if _, err := Open(filepath.Join(dir, "b.cqg"), 16*page, page+1, false); !errors.Is(err, ErrBadSize) {
		t.Errorf("chunkSize=page+1: %v, want ErrBadSize", err)
	}
	if _, err := Open(filepath.Join(dir, "c.cqg"), 4*page, 8*page, false); !errors.Is(err, ErrBadSize) {
		t.Errorf("chunkSize>maxSize: %v, want ErrBadSize", err)
	}
}

func TestCloseTwice(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.cqg")
	f, err := Open(p, 16*page, 4*page, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Errorf("second Close = %v, want nil", err)
	}
}
