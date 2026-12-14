// Package mmapfile maps a file once at a fixed maximum size with MAP_SHARED and
// grows the file underneath it in whole chunks, so every process mapping the
// same path sees the same bytes.
package mmapfile

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

var (
	// ErrBadSize reports a maxSize or chunkSize that is not a positive
	// multiple of the page size, or a chunkSize above maxSize.
	ErrBadSize = errors.New("mmapfile: size must be a positive multiple of the page size with chunkSize <= maxSize")
	// ErrFull reports a request to grow the file past its mapped maximum size.
	ErrFull = errors.New("mmapfile: file would exceed its maximum size")
	// ErrReadOnly reports a request to grow a file opened read-only.
	ErrReadOnly = errors.New("mmapfile: file is read-only")
)

// File is a file mapped at a fixed maximum size. Only the first Length()
// bytes of the mapping are backed by the file; touching bytes past that
// raises SIGBUS, so callers check Readable first.
type File struct {
	f         *os.File
	data      []byte
	maxSize   int64
	chunkSize int64
	readOnly  bool
	length    atomic.Int64

	mu     sync.Mutex // serialises growth and Close
	closed bool
}

// Open opens (and, when writable, creates) path and maps maxSize bytes of it.
// A writable open makes the file at least chunkSize long and never shrinks it.
// A read-only open of a missing file returns an error wrapping fs.ErrNotExist.
func Open(path string, maxSize, chunkSize int64, readOnly bool) (*File, error) {
	page := int64(os.Getpagesize())
	if maxSize <= 0 || chunkSize <= 0 || maxSize%page != 0 || chunkSize%page != 0 || chunkSize > maxSize {
		return nil, fmt.Errorf("open %s (max %d, chunk %d): %w", path, maxSize, chunkSize, ErrBadSize)
	}

	flag, prot := os.O_RDWR|os.O_CREATE, unix.PROT_READ|unix.PROT_WRITE
	if readOnly {
		flag, prot = os.O_RDONLY, unix.PROT_READ
	}
	f, err := os.OpenFile(path, flag, 0o644)
	if err != nil {
		return nil, err
	}

	size, err := statSize(f)
	if err != nil {
		f.Close()
		return nil, err
	}
	if !readOnly && size < chunkSize {
		if err := unix.Ftruncate(int(f.Fd()), chunkSize); err != nil {
			f.Close()
			return nil, fmt.Errorf("ftruncate %s: %w", path, err)
		}
		size = chunkSize
	}

	data, err := unix.Mmap(int(f.Fd()), 0, int(maxSize), prot, unix.MAP_SHARED)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("mmap %s: %w", path, err)
	}

	m := &File{f: f, data: data, maxSize: maxSize, chunkSize: chunkSize, readOnly: readOnly}
	m.length.Store(size)
	return m, nil
}

func statSize(f *os.File) (int64, error) {
	var st unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &st); err != nil {
		return 0, fmt.Errorf("fstat %s: %w", f.Name(), err)
	}
	return st.Size, nil
}

// Bytes returns the whole maxSize mapping. Callers only touch bytes that
// Readable allows.
func (m *File) Bytes() []byte { return m.data }

// Length returns the cached file length.
func (m *File) Length() int64 { return m.length.Load() }

// EnsureLength grows the file, if it is shorter than n, to n rounded up to a
// multiple of the chunk size.
func (m *File) EnsureLength(n int64) error {
	if m.readOnly {
		return ErrReadOnly
	}
	if n > m.maxSize {
		return fmt.Errorf("ensure length %d of %s (max %d): %w", n, m.f.Name(), m.maxSize, ErrFull)
	}
	if n <= m.length.Load() {
		return nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	// Another process may already have grown the file further.
	size, err := statSize(m.f)
	if err != nil {
		return err
	}
	if size < n {
		size = (n + m.chunkSize - 1) / m.chunkSize * m.chunkSize
		if size > m.maxSize {
			size = m.maxSize
		}
		if err := unix.Ftruncate(int(m.f.Fd()), size); err != nil {
			return fmt.Errorf("ftruncate %s: %w", m.f.Name(), err)
		}
	}
	m.length.Store(size)
	return nil
}

// Readable reports whether bytes [off, off+n) are backed by the file. When the
// cached length says no, it re-reads the length with fstat and checks again.
func (m *File) Readable(off, n int64) bool {
	if off < 0 || n < 0 {
		return false
	}
	end := off + n
	if end > m.maxSize {
		return false
	}
	if end <= m.length.Load() {
		return true
	}
	size, err := statSize(m.f)
	if err != nil {
		return false
	}
	for {
		cur := m.length.Load()
		if size <= cur || m.length.CompareAndSwap(cur, size) {
			break
		}
	}
	return end <= m.length.Load()
}

// Sync flushes the mapping to the file with msync(MS_SYNC).
func (m *File) Sync() error {
	if err := unix.Msync(m.data, unix.MS_SYNC); err != nil {
		return fmt.Errorf("msync %s: %w", m.f.Name(), err)
	}
	return nil
}

// Close unmaps the file and closes it. Calling it again returns nil.
func (m *File) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil
	}
	m.closed = true
	err := unix.Munmap(m.data)
	m.data = nil
	if cerr := m.f.Close(); err == nil {
		err = cerr
	}
	return err
}
