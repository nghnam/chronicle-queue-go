# Chronicle Queue Go port: design

Date: 2026-12-14. Status: approved by the owner in conversation (format A, 13-step order).

## Intent

Port Chronicle Queue (Java, `~/workspace/Chronicle-Queue`, Apache 2.0) to Go in
`github.com/nghnam/chronicle-queue-go`: a persisted, low-latency, broker-less message queue
backed by memory-mapped files, with one writer at a time (cross-process lock) and many
lock-free readers, in the same process or other processes.

The port is built unattended by the factory, one GitHub issue per step, each step merged
before the next is planned. The owner reviews every PR.

## Goals

- The Java architecture, expressed in idiomatic Go: roll cycles, one memory-mapped file per
  cycle, a sparse two-level index, a table store for queue metadata and the write lock,
  appender, tailer, named tailers, file lifecycle, and a `cq` command-line tool.
- Same concepts and names where they carry meaning (index = cycle and sequence packed into
  an int64; roll cycle names such as `FAST_DAILY`), so Java users recognise them.
- Low latency: appending and reading a small message do not allocate on the hot path.
- Safe across processes: writers in several processes, readers in others, a crashed writer
  does not leave the queue locked forever.

## Non-goals

- **Byte compatibility with Java `.cq4` / `.cq4t` files** (chosen: format A). Go and Java
  cannot read each other's queues. The file suffixes differ on purpose (below) so Java
  tools never open a Go queue by mistake.
- Method writers and readers (Java interface proxies), Chronicle Wire, any built-in
  message encoding: payloads are `[]byte`; callers bring their own encoding.
- Async mode, replication, encryption (enterprise or out of scope), Windows.

## Anti-goals

- A port that passes its tests but loses or corrupts messages when a writer crashes
  mid-write, or when readers and writers run in different processes.
- Hot-path allocation or a global mutex for readers.

## Constraints

- Go 1.26, module `github.com/nghnam/chronicle-queue-go`, package `chroniclequeue` at the
  module root for the public API; internal packages under `internal/` as needed; the
  command under `cmd/cq`.
- Dependencies: the standard library and `golang.org/x/sys/unix` only (tests: standard
  library only).
- Platforms: macOS and Linux (amd64, arm64).
- Gates on every PR: `go build ./...`, `go vet ./...`, `go test -race ./...`.
- Each step fits one factory issue: at most about 400 changed lines of code and 800 of
  tests.
- The Java source is the reference for behaviour. Factory sessions can read it with
  `git -C /Users/namnh/workspace/Chronicle-Queue ls-files|grep|show`.

## Approaches considered

- **A. Go-native file format, same architecture** (chosen). Keeps the Java design (roll
  cycles, per-cycle mmap files, header words, sparse index, table store) but with simple
  fixed binary layouts of our own. About 13 issues. Cannot share queues with Java.
- **B. Byte-compatible with Java `.cq4`.** Java and Go processes could share a queue, but
  it needs a port of Chronicle Wire's binary format and exact layouts, fixtures produced by
  Java, and roughly doubles the work. Rejected: interop was not a goal, and adding it later
  would mean rewriting the storage layer, which the owner accepted.

## Design (format A)

### Roll cycles and indexes (step 1)

A roll cycle has a name, a length, an index count and an index spacing, exactly as the Java
enums `RollCycles`, `LegacyRollCycles`, `LargeRollCycles`, `SparseRollCycles` and
`TestRollCycles`, with the arithmetic of `RollCycleArithmetic`:
`cycleShift = max(32, log2(indexCount)*2 + log2(indexSpacing))`; an index is
`cycle << cycleShift | sequence`. The cycle for a time is `(nowMillis - epoch) / length`.

Cycle file names: the UTC start time of the cycle formatted with the Java pattern
translated to a Go time layout, followed by the cycle's literal suffix (e.g. `20261214F`).
The epoch used for names is truncated to whole days as in Java's `RollingResourcesCache`.
`WEEKLY` uses the start date of the week plus `W` (`yyyyMMdd'W'`) instead of Java's
locale-dependent `YYYY'W'ww`.

### Files

- Cycle files: `<name>.cqg`. Queue metadata and lock: `metadata.cqgt`. (Java uses `.cq4`
  and `metadata.cq4t`.)
- Cycle file layout: a fixed header block (magic, format version, roll cycle name, index
  count and spacing, epoch, write position, position of the top-level index), then the data
  area of records.
- Each cycle file is mapped once at a maximum size and grows with `ftruncate`; readers map
  the same file.

### Records (step 2)

Each record starts with a 4-byte header word, as in Java's Wire header:
bit 31 = not complete (being written), bit 30 = metadata, bits 0-29 = length. A writer
reserves the word with an atomic compare-and-swap from 0, writes the payload, then
publishes the length with the not-complete bit cleared. A special header value marks end
of cycle (EOF). Readers spin or return "not ready" on a not-complete record and never
read past it.

### Index (step 5)

A sparse two-level index as in `SCQIndexing`: a top-level array of `indexCount` positions
pointing to second-level arrays of `indexCount` positions, each holding the position of
every `indexSpacing`-th record. Index arrays are stored as metadata records in the data
area. Seeking to a sequence goes to the nearest indexed record and scans forward.

### Table store (step 3)

`metadata.cqgt`: a small fixed-layout mmap file of named int64 slots (for example the last
cycle, named tailer positions, the write lock). The write lock is a slot holding the owner
(process id and a token); taken with compare-and-swap; a lock whose owner process is dead
can be recovered (as Java's `TableStoreWriteLock` and `forceUnlockIfProcessIsDead`).

### Queue, appender, tailer (steps 4, 6, 7, 8)

- Builder with options: directory, roll cycle, epoch, block size, time provider (for tests),
  read-only.
- Appender: takes the write lock per write, rolls to a new cycle when the time provider says
  so, writes EOF into the previous cycle, indexes, returns the index of what it wrote.
- Tailer: forward and backward direction, `ToStart`, `ToEnd`, `MoveToIndex`, reading across
  cycles and EOF markers, an API that lets the caller read without allocating.
- Several processes can write (one at a time, via the lock) and read at once; tests run
  child processes by re-executing the test binary.

### Later steps (planned when reached)

9. Named tailers: position stored in the table store, survives restart.
10. Queue queries: last index, count excerpts between indexes, excerpts in a cycle, binary
    search over a comparator.
11. File lifecycle: store-file listeners (acquired, released), directory listing refresh,
    removing old cycle files safely.
12. `cq` tool: `dump`, `read` with the Java `ChronicleReaderMain` flags that apply.
13. `cq` tool: `append`, `unlock`, `info`; benchmarks with `go test -bench`.

## Order of work

1. Project skeleton and roll cycles. 2. Memory-mapped file and record header word.
3. Table store and write lock. 4. Cycle file: sequential write and read.
5. Sparse index and seek. 6. Queue, builder, directory listing, appender rolling.
7. Tailer. 8. Multi-process writers and lock recovery. 9-13 as above.

Each step is planned in detail only after the previous one is merged, so its plan matches
the code that exists.

## Left to the builder

Exact Go type and function names beyond those fixed in each step's plan, internal file
layout offsets, and test structure, as long as the behaviour above holds.

## Calls made by Claude (owner may revise)

- Module path, `.cqg` / `metadata.cqgt` suffixes, root package `chroniclequeue`.
- `WEEKLY` file names use the week's start date.
- Payloads are `[]byte`; no encoding library.
