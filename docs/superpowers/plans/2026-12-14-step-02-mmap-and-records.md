# Step 2: Memory-Mapped File and Record Header Word Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Two internal building blocks for cycle files: a growable shared memory-mapped file, and the record framing protocol (4-byte header word written with compare-and-swap).

**Architecture:** `internal/mmapfile` maps a file once at a fixed maximum size with `MAP_SHARED` and grows the file underneath with `ftruncate` in whole chunks, so every process mapping the same path sees the same bytes. `internal/record` is pure functions over a `[]byte` (the mapping): reserve a header word with CAS from 0, publish the length, mark end of cycle, and read a header's state. Payloads are 8-byte aligned so later steps can store atomic int64 index entries inside metadata records.

**Tech Stack:** Go 1.26, `golang.org/x/sys/unix` (Mmap, Munmap, Msync, Ftruncate, Fstat), `sync/atomic`, `unsafe`.

**Spec:** `docs/specs/2026-12-14-chronicle-queue-go-port-design.md` (sections "Files", "Records (step 2)"). Java reference for the header bits: Chronicle Wire `Wires.NOT_COMPLETE`, `META_DATA`, `LENGTH_MASK`, `END_OF_DATA`; queue usage in `src/main/java/net/openhft/chronicle/queue/impl/single/StoreAppender.java` and `StoreTailer.java` (`git -C /Users/namnh/workspace/Chronicle-Queue show HEAD:<path>`).

## Global Constraints

- Module `github.com/nghnam/chronicle-queue-go`; new packages under `internal/`; nothing exported from the root package changes.
- Go 1.26; dependencies: standard library plus `golang.org/x/sys/unix` (add with `go get golang.org/x/sys@latest`); tests use the standard library only.
- Platforms: macOS and Linux (amd64, arm64); use only `unix` calls available on both.
- Gates: `go build ./...`, `go vet ./...`, `go test -race ./...` all pass.
- Header word bits (Go-native, same values as Java Wire): `NotComplete = 0x80000000`, `MetaData = 0x40000000`, `LengthMask = 0x3FFFFFFF`, `EndOfData = NotComplete | MetaData`. Header value 0 means "nothing written here yet".

## Review Focus

1. A reader must never touch bytes past the file's current length (SIGBUS on a mapping larger than the file). `Readable` refreshes the length with `fstat` before saying no. Test: `TestReadableRefreshesLength` (Task 1).
2. Opening a file that another process already grew must not shrink it. Test: `TestOpenExistingKeepsLength` (Task 1).
3. Two writers racing for the same header word: exactly one wins. Test: `TestConcurrentReserveOneWinner` (Task 2).
4. A data record with an empty payload would publish header 0, which reads as "nothing written". It is rejected. Test: `TestPublishRejects` (Task 2).
5. A payload longer than `LengthMask` or a header position that is not `8k+4` is rejected with an error, not written. Test: `TestPublishRejects`, `TestReserveRejectsMisaligned` (Task 2).

---

### Task 1: `internal/mmapfile`: shared, growable mapping

**Files:**
- Create: `internal/mmapfile/mmapfile.go`
- Test: `internal/mmapfile/mmapfile_test.go`
- Modify: `go.mod`, `go.sum` (add `golang.org/x/sys`)

**Interfaces:**
- Consumes: nothing.
- Produces:
  - `type File struct` (unexported fields)
  - `func Open(path string, maxSize, chunkSize int64, readOnly bool) (*File, error)`: writable opens create the file (mode 0644) and make its length at least `chunkSize`; read-only opens fail with an `fs.ErrNotExist`-wrapping error if the file is missing. Maps `maxSize` bytes (`PROT_READ` or `PROT_READ|PROT_WRITE`, `MAP_SHARED`). `maxSize` and `chunkSize` must be positive multiples of `os.Getpagesize()` with `chunkSize <= maxSize`, else `ErrBadSize`.
  - `func (f *File) Bytes() []byte` (the whole `maxSize` mapping; callers only touch bytes `Readable` allows)
  - `func (f *File) Length() int64` (cached file length)
  - `func (f *File) EnsureLength(n int64) error`: if `n` is above the file length, grow (ftruncate) to `n` rounded up to a multiple of `chunkSize`; `n > maxSize` returns `ErrFull`; on a read-only file returns `ErrReadOnly`.
  - `func (f *File) Readable(off, n int64) bool`: true when `off+n <= length`; if not, re-reads the length with `fstat` and checks again.
  - `func (f *File) Sync() error` (msync), `func (f *File) Close() error` (munmap then close; safe to call twice)
  - `var ErrBadSize, ErrFull, ErrReadOnly error`

- [ ] **Step 1: Write the failing tests** (use `t.TempDir()`, page = `int64(os.Getpagesize())`):
  - `TestOpenCreatesChunk`: writable `Open(p, 16*page, 4*page, false)`; `Length() == 4*page`; `os.Stat(p).Size() == 4*page`; `len(Bytes()) == 16*page`.
  - `TestEnsureLengthGrowsByChunk`: after `EnsureLength(4*page+1)`, `Length() == 8*page` and the file size matches; `EnsureLength(3*page)` changes nothing; `EnsureLength(16*page+1)` returns `ErrFull`.
  - `TestSharedMappingSeesWrites`: two writable `Open`s of the same path; bytes written through the first `Bytes()` are read back through the second without `Sync`.
  - `TestReopenReadOnly`: write `"hello"` at offset 100, `Close`, reopen read-only, read it back; `EnsureLength` on it returns `ErrReadOnly`.
  - `TestOpenExistingKeepsLength`: grow a file to `12*page`, close, reopen writable with `chunkSize = 4*page`: `Length() == 12*page`.
  - `TestReadableRefreshesLength`: writer at `4*page`, read-only reader of the same path: `reader.Readable(6*page, 8)` is false; after `writer.EnsureLength(6*page+8)`, `reader.Readable(6*page, 8)` is true.
  - `TestOpenRejects`: read-only open of a missing path → `errors.Is(err, fs.ErrNotExist)`; `chunkSize = page+1` or `chunkSize > maxSize` → `ErrBadSize`.
  - `TestCloseTwice`: second `Close` returns nil.

- [ ] **Step 2: Run to verify they fail**
  Run: `go test ./internal/mmapfile/`
  Expected: FAIL (package does not exist / undefined `Open`).

- [ ] **Step 3: Implement `internal/mmapfile/mmapfile.go`** with `unix.Mmap`, `unix.Ftruncate`, `unix.Fstat`, `unix.Msync(b, unix.MS_SYNC)`, `unix.Munmap`. A writable open grows the file to `chunkSize` only if it is shorter (never truncates down). The cached length is an `atomic.Int64` so `Readable` is safe from several goroutines.

- [ ] **Step 4: Run to verify they pass**
  Run: `go test -race ./internal/mmapfile/`
  Expected: PASS.

- [ ] **Step 5: Commit**
  ```bash
  git add go.mod go.sum internal/mmapfile
  git commit -m "feat: shared growable memory-mapped file"
  ```

### Task 2: `internal/record`: header word protocol

**Files:**
- Create: `internal/record/record.go`
- Test: `internal/record/record_test.go`

**Interfaces:**
- Consumes: nothing (works on any `[]byte`; tests use `make([]byte, n)`, later steps pass `mmapfile.File.Bytes()`).
- Produces:
  - `const NotComplete uint32 = 0x80000000`, `MetaData uint32 = 0x40000000`, `LengthMask uint32 = 0x3FFFFFFF`, `EndOfData = NotComplete | MetaData`
  - `type State int` with `const ( Empty State = iota; InProgress; Ready; EOF )`
  - `var ErrMisaligned, ErrEmpty, ErrTooLarge error`
  - `func Valid(pos int64) bool` (header positions are `pos % 8 == 4`, so payloads start 8-byte aligned)
  - `func First(dataStart int64) int64` (smallest valid position `>= dataStart`)
  - `func Next(pos int64, payloadLen int) int64` (position of the following header)
  - `func TryReserve(buf []byte, pos int64, meta bool) (bool, error)`: CAS the header at `pos` from 0 to `NotComplete` (`| MetaData` if meta); false if already taken.
  - `func Publish(buf []byte, pos int64, payloadLen int, meta bool) error`: atomically store `uint32(payloadLen)` (`| MetaData` if meta), clearing `NotComplete`. The caller has copied the payload to `Payload(...)` first.
  - `func TryWriteEOF(buf []byte, pos int64) bool`: CAS 0 → `EndOfData`.
  - `func Load(buf []byte, pos int64) (state State, payloadLen int, meta bool)`: atomic load; 0 → `Empty`; `EndOfData` → `EOF`; `NotComplete` set → `InProgress`; otherwise `Ready` with length and meta bit.
  - `func Payload(buf []byte, pos int64, payloadLen int) []byte` (`buf[pos+4 : pos+4+payloadLen]`, no copy)

- [ ] **Step 1: Write the failing tests**
  - `TestPositions` (table): `First(0) == 4`, `First(4) == 4`, `First(5) == 12`, `First(64) == 68`; `Next(4, 0) == 12` (meta only), `Next(4, 1) == 12`, `Next(4, 4) == 12`, `Next(4, 5) == 20`, `Next(12, 8) == 28`; `Valid(4)`, `Valid(12)`, `!Valid(8)`, `!Valid(6)`; for every `n` in 1..64: `Valid(Next(4, n))` and `Next(4, n) >= 4+4+int64(n)`.
  - `TestWriteRead`: buffer 1024; `Load(buf, 4)` is `Empty`; `TryReserve(buf, 4, false)` → true; `Load` → `InProgress`; copy `"hello"` into `Payload(buf, 4, 5)`; `Publish(buf, 4, 5, false)`; `Load` → `Ready, 5, false`; `Payload` equals `"hello"`; second `TryReserve(buf, 4, false)` → false. Meta record at `Next(4,5)` with `Publish(..., 0, true)` loads as `Ready, 0, true`.
  - `TestEOF`: `TryWriteEOF(buf, 4)` → true and `Load` → `EOF`; `TryWriteEOF` on a reserved position → false; `TryReserve` on an EOF position → false.
  - `TestPublishRejects`: `Publish(buf, 4, 0, false)` → `ErrEmpty`; `Publish(buf, 4, int(LengthMask)+1, false)` → `ErrTooLarge`; header stays as it was in both cases.
  - `TestReserveRejectsMisaligned`: `TryReserve(buf, 8, false)` returns `false, ErrMisaligned`; `Publish(buf, 6, 1, false)` → `ErrMisaligned`.
  - `TestConcurrentReserveOneWinner`: 16 goroutines, 1000 rounds, each round all race `TryReserve` on a fresh position; exactly one `true` per round (run under `-race`).
  - `TestReaderSeesCompletePayload`: a writer goroutine appends 10 000 records (payload = 8-byte little-endian counter) one after another with `TryReserve` → copy → `Publish`; a reader goroutine follows from `First(0)`, spinning on `Empty`/`InProgress`, and checks it sees counters 0..9999 in order with correct lengths.

- [ ] **Step 2: Run to verify they fail**
  Run: `go test ./internal/record/`
  Expected: FAIL (undefined identifiers).

- [ ] **Step 3: Implement `internal/record/record.go`.** Header access is `(*uint32)(unsafe.Pointer(&buf[pos]))` with `atomic.LoadUint32` / `CompareAndSwapUint32` / `StoreUint32` (`pos` is 4-aligned by `Valid`, so the word is aligned when `buf` is 8-aligned, which `make` and `mmap` both give). `Next`:
  ```
  next = alignUp(pos + 4 + payloadLen + 4, 8) - 4
  ```

- [ ] **Step 4: Run to verify they pass**
  Run: `go build ./... && go vet ./... && go test -race ./...`
  Expected: all pass.

- [ ] **Step 5: Commit**
  ```bash
  git add internal/record
  git commit -m "feat: record header word protocol"
  ```
