# Step 1: Roll Cycles Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add the roll cycle catalogue of Chronicle Queue to the Go port: index arithmetic, the cycle for a time, and cycle file names in both directions.

**Architecture:** One immutable `RollCycle` value per Java roll cycle, created by a single constructor that applies `RollCycleArithmetic`. Exported package-level variables hold the 28 cycles; lookup by Java name. File names are the cycle's UTC start time in a Go time layout plus a literal suffix kept apart from the layout. A small `TimeProvider` interface lets later steps (the appender) and tests control time.

**Tech Stack:** Go 1.26, standard library only (`time`, `math/bits`, `sync/atomic`, `errors`, `fmt`, `strings`).

**Spec:** `docs/specs/2026-12-14-chronicle-queue-go-port-design.md` (section "Roll cycles and indexes (step 1)"). Java reference: `src/main/java/net/openhft/chronicle/queue/RollCycles.java`, `rollcycles/*.java`, `impl/RollingResourcesCache.java`, readable with `git -C /Users/namnh/workspace/Chronicle-Queue show HEAD:<path>`.

## Global Constraints

- Module `github.com/nghnam/chronicle-queue-go`; package `chroniclequeue` at the module root.
- Go 1.26; standard library only in this step (no new `go.mod` requirements).
- Platforms: macOS and Linux (amd64, arm64); nothing platform-specific in this step.
- Gates: `go build ./...`, `go vet ./...`, `go test -race ./...` all pass.
- Payloads are `[]byte`; no encoding library (not touched here).
- Go-native: names and layouts follow the table below; Java byte compatibility is a non-goal.

## Review Focus

1. Suffixes containing digits (`T4`, `T1`, `T2`, `T8`) must not be read by Go's time layout parser: the suffix is appended and stripped as a literal, never part of the layout. Test: round trip for every cycle (Task 2).
2. A name that does not belong to the cycle (wrong suffix, other cycle's file, a `.cqg` extension left on, trailing text, a time that is not a cycle boundary) returns an error, never a wrong cycle number. Test: `TestParseFileNameRejects` (Task 2).
3. An epoch with an intraday offset (rolling at 17:00) or a negative epoch names files by the day-floored epoch exactly as Java's `RollingResourcesCache`. Test: `TestFileNameEpochFloor` (Task 2).
4. A sequence larger than the mask wraps (Java masks it) and does not leak into the cycle bits. Test: `TestToIndexMasksSequence` (Task 1).
5. A time before the epoch gives cycle 0 for the first cycle's span (Java integer division truncates toward zero). Test: `TestCurrentBeforeEpoch` (Task 2).

---

## Roll cycle table (values from the Java enums)

Layout and suffix are the Go translation of the Java pattern (`yyyyMMdd` → `20060102`, `-HH` → `-15`, `mm` → `04`, `ss` → `05`; the quoted literal is the suffix). `WEEKLY` uses the week's start date (spec decision).

| Go var | Name() | layout | suffix | length ms | indexCount | indexSpacing | defaultEpoch |
|---|---|---|---|---|---|---|---|
| FiveMinutely | FIVE_MINUTELY | 20060102-1504 | V | 300000 | 2048 | 256 | 0 |
| TenMinutely | TEN_MINUTELY | 20060102-1504 | X | 600000 | 2048 | 256 | 0 |
| TwentyMinutely | TWENTY_MINUTELY | 20060102-1504 | XX | 1200000 | 2048 | 256 | 0 |
| HalfHourly | HALF_HOURLY | 20060102-1504 | H | 1800000 | 2048 | 256 | 0 |
| FastHourly | FAST_HOURLY | 20060102-15 | F | 3600000 | 4096 | 256 | 0 |
| TwoHourly | TWO_HOURLY | 20060102-15 | II | 7200000 | 4096 | 256 | 0 |
| FourHourly | FOUR_HOURLY | 20060102-15 | IV | 14400000 | 4096 | 256 | 0 |
| SixHourly | SIX_HOURLY | 20060102-15 | VI | 21600000 | 4096 | 256 | 0 |
| FastDaily | FAST_DAILY | 20060102 | F | 86400000 | 4096 | 256 | 0 |
| Weekly | WEEKLY | 20060102 | W | 604800000 | 4096 | 256 | 259200000 |
| Minutely | MINUTELY | 20060102-1504 | (none) | 60000 | 2048 | 16 | 0 |
| Hourly | HOURLY | 20060102-15 | (none) | 3600000 | 4096 | 16 | 0 |
| Daily | DAILY | 20060102 | (none) | 86400000 | 8192 | 64 | 0 |
| LargeHourly | LARGE_HOURLY | 20060102-15 | L | 3600000 | 8192 | 64 | 0 |
| LargeDaily | LARGE_DAILY | 20060102 | L | 86400000 | 32768 | 128 | 0 |
| XLargeDaily | XLARGE_DAILY | 20060102 | X | 86400000 | 32768 | 256 | 0 |
| HugeDaily | HUGE_DAILY | 20060102 | H | 86400000 | 32768 | 1024 | 0 |
| SmallDaily | SMALL_DAILY | 20060102 | S | 86400000 | 8192 | 8 | 0 |
| LargeHourlySparse | LARGE_HOURLY_SPARSE | 20060102-15 | LS | 3600000 | 4096 | 1024 | 0 |
| LargeHourlyXSparse | LARGE_HOURLY_XSPARSE | 20060102-15 | LX | 3600000 | 2048 | 1048576 | 0 |
| HugeDailyXSparse | HUGE_DAILY_XSPARSE | 20060102 | HX | 86400000 | 16384 | 1048576 | 0 |
| TestSecondly | TEST_SECONDLY | 20060102-150405 | T | 1000 | 2048 | 4 | 0 |
| Test4Secondly | TEST4_SECONDLY | 20060102-150405 | T4 | 1000 | 32 | 4 | 0 |
| TestHourly | TEST_HOURLY | 20060102-15 | T | 3600000 | 16 | 4 | 0 |
| TestDaily | TEST_DAILY | 20060102 | T1 | 86400000 | 8 | 1 | 0 |
| Test2Daily | TEST2_DAILY | 20060102 | T2 | 86400000 | 16 | 2 | 0 |
| Test4Daily | TEST4_DAILY | 20060102 | T4 | 86400000 | 32 | 4 | 0 |
| Test8Daily | TEST8_DAILY | 20060102 | T8 | 86400000 | 128 | 8 | 0 |

`AllRollCycles()` returns them in this order (Java `RollCycles.all()`: standard, legacy, large, sparse, test).

---

### Task 1: Roll cycle catalogue and index arithmetic

**Files:**
- Create: `rollcycle.go`
- Test: `rollcycle_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces:
  - `type RollCycle struct` (unexported fields; used as `*RollCycle`)
  - `const MaxIndexCount = 32 << 10`
  - the 28 `*RollCycle` vars of the table; `var DefaultRollCycle = FastDaily`
  - `func AllRollCycles() []*RollCycle` (a fresh slice each call)
  - `func RollCycleByName(name string) (*RollCycle, bool)`
  - methods: `Name() string`, `LengthMillis() int64`, `Length() time.Duration`, `IndexCount() int`, `IndexSpacing() int`, `DefaultEpoch() int64`, `MaxMessagesPerCycle() int64`, `ToIndex(cycle int, sequence int64) int64`, `ToCycle(index int64) int`, `ToSequence(index int64) int64`

- [ ] **Step 1: Write the failing tests** in `rollcycle_test.go`:
  - `TestArithmetic` (table): for `FiveMinutely` shift 32 / max 1073741824; `FastDaily` max 4294967295; `HugeDaily` max 1099511627775 and `ToIndex(1, 0) == 1<<40`; `TestDaily` max 64, `IndexCount() == 8`, `IndexSpacing() == 1`; `HugeDailyXSparse` max 281474976710655 and `ToIndex(1,0) == 1<<48`; `LargeHourlyXSparse` max 4398046511103; `Minutely` max 67108864; `Daily` max 4294967295; `Test4Daily` max 4096. (Shift is checked through `ToIndex(1, 0) == 1<<shift`.)
  - `TestIndexRoundTrip`: for every cycle in `AllRollCycles()`, for cycles `{0, 1, 20801}` and sequences `{0, 1, MaxMessagesPerCycle()-1}`: `ToCycle(ToIndex(c, s)) == c` and `ToSequence(ToIndex(c, s)) == s`.
  - `TestToIndexMasksSequence`: `FastDaily.ToIndex(5, 1<<32 + 7) == FastDaily.ToIndex(5, 7)`.
  - `TestCatalogue`: `len(AllRollCycles()) == 28`; first is `FiveMinutely`, last is `Test8Daily`; names are unique; `RollCycleByName("FAST_DAILY")` returns `FastDaily, true`; `RollCycleByName("NOPE")` returns `nil, false`; `DefaultRollCycle == FastDaily`; `Weekly.DefaultEpoch() == 259200000`; `FastDaily.Length() == 24*time.Hour`; mutating the returned slice does not change a second `AllRollCycles()` call.

- [ ] **Step 2: Run to verify they fail**
  Run: `go test -run 'TestArithmetic|TestIndexRoundTrip|TestToIndexMasksSequence|TestCatalogue' ./...`
  Expected: FAIL (build errors: undefined `FastDaily` etc.).

- [ ] **Step 3: Implement `rollcycle.go`**
  One unexported constructor `newRollCycle(name, layout, suffix string, lengthMillis int64, indexCount, indexSpacing int, defaultEpoch int64) *RollCycle` (layout and suffix are stored for Task 2). It computes, as Java's `RollCycleArithmetic`:
  ```
  indexCount'   = nextPower2(indexCount, 8)    // smallest power of 2 >= indexCount, at least 8
  indexSpacing' = nextPower2(indexSpacing, 1)
  shift         = max(32, log2(indexCount)*2 + log2(indexSpacing))   // floor log2 of the raw arguments
  mask          = 1<<shift - 1
  maxMessages   = min(mask, indexCount' * indexCount' * indexSpacing')
  ToIndex       = int64(cycle)<<shift + (sequence & mask)
  ToSequence    = index & mask
  ToCycle       = int(index >> shift)
  ```
  Panic in the constructor if `indexCount' > MaxIndexCount` (programming error; all table rows are valid). `IndexCount()`/`IndexSpacing()` return the rounded values.

- [ ] **Step 4: Run to verify they pass**
  Run: `go test -race ./...`
  Expected: PASS.

- [ ] **Step 5: Commit**
  ```bash
  git add rollcycle.go rollcycle_test.go
  git commit -m "feat: roll cycle catalogue and index arithmetic"
  ```

### Task 2: Time provider, current cycle and cycle file names

**Files:**
- Create: `timeprovider.go`, `rollcycle_names.go`
- Test: `rollcycle_names_test.go`, `timeprovider_test.go`

**Interfaces:**
- Consumes: `*RollCycle` and its fields from Task 1 (layout, suffix, lengthMillis).
- Produces:
  - `type TimeProvider interface { CurrentTimeMillis() int64 }`
  - `var SystemTimeProvider TimeProvider` (wall clock, `time.Now().UnixMilli()`)
  - `type SetTimeProvider struct` (zero value at millis 0; safe for concurrent use via `atomic.Int64`) with `func NewSetTimeProvider(millis int64) *SetTimeProvider`, `Set(millis int64)`, `Advance(d time.Duration)`, `CurrentTimeMillis() int64`
  - `func (rc *RollCycle) Current(nowMillis, epochMillis int64) int`
  - `func (rc *RollCycle) FileName(cycle int, epochMillis int64) string` (no extension)
  - `func (rc *RollCycle) ParseFileName(name string, epochMillis int64) (int, error)` (name without extension)
  - `var ErrBadFileName = errors.New(...)`; parse errors wrap it (`errors.Is` works)

- [ ] **Step 1: Write the failing tests**
  - `timeprovider_test.go` `TestSetTimeProvider`: `NewSetTimeProvider(1000)` reads 1000; `Advance(2*time.Second)` → 3000; `Set(5)` → 5; `SystemTimeProvider.CurrentTimeMillis()` is within 1 s of `time.Now().UnixMilli()`; 8 goroutines calling `Advance(time.Millisecond)` 1000 times each end at start + 8000 (run under `-race`).
  - `rollcycle_names_test.go`:
    - `TestFileName` (table, epoch 0 unless noted): `FastDaily` cycle 20000 → `"20241004F"`; `FastHourly` 0 → `"19700101-00F"`; `FiveMinutely` 1 → `"19700101-0005V"`; `Test4Secondly` 61 → `"19700101-000101T4"`; `Daily` 20000 → `"20241004"`; `Weekly` cycle 0 with epoch `Weekly.DefaultEpoch()` → `"19700104W"`.
    - `TestFileNameEpochFloor`: `FastDaily.FileName(1, -3600000) == "19700101F"`; `FastDaily.FileName(1, 61200000) == "19700102F"`.
    - `TestFileNameRoundTrip`: for every cycle in `AllRollCycles()`, epochs `{0, rc.DefaultEpoch(), 61200000}`, cycles `{0, 1, 1000, 20801}`: `ParseFileName(FileName(c, e), e)` returns `c, nil`.
    - `TestParseFileNameRejects`: each returns an error with `errors.Is(err, ErrBadFileName)`: `FastDaily.ParseFileName("20241004", 0)` (missing suffix), `("20241004H", 0)` (wrong suffix), `("20241004F.cqg", 0)`, `("2024100F", 0)`, `("20241004Fx", 0)`, `FastHourly.ParseFileName("20241004F", 0)` (daily name to hourly cycle), `Weekly.ParseFileName("19700105W", Weekly.DefaultEpoch())` (not a cycle boundary), `Test4Daily.ParseFileName("", 0)`.
    - `TestCurrent`: `FastDaily.Current(time.Date(2026,12,14,12,0,0,0,time.UTC).UnixMilli(), 0) == 20801`; with epoch 61200000 at `1970-01-02T16:59:59.999Z` → 0, at `1970-01-02T17:00Z` → 1.
    - `TestCurrentBeforeEpoch`: `FastDaily.Current(59940000, 61200000) == 0`.

- [ ] **Step 2: Run to verify they fail**
  Run: `go test -run 'TestSetTimeProvider|TestFileName|TestParseFileName|TestCurrent' ./...`
  Expected: FAIL (undefined `NewSetTimeProvider`, `FileName`, ...).

- [ ] **Step 3: Implement**
  - `timeprovider.go`: as in Interfaces.
  - `rollcycle_names.go`:
    - `Current`: `int((nowMillis - epochMillis) / rc.lengthMillis)` (Go's truncating division matches Java).
    - name epoch, exactly as Java `RollingResourcesCache`:
      ```
      mid := epoch % 86400000
      nameEpoch := epoch - mid
      if mid < 0 { nameEpoch = -86400000 }
      ```
    - `FileName`: `time.UnixMilli(int64(cycle)*lengthMillis + nameEpoch).UTC().Format(layout) + suffix`.
    - `ParseFileName`: the name must end with the suffix (`strings.CutSuffix`); parse the rest with `time.ParseInLocation(layout, rest, time.UTC)`; reject unless `t.Format(layout) == rest` and `(t.UnixMilli() - nameEpoch) % lengthMillis == 0`; return `int((t.UnixMilli() - nameEpoch) / lengthMillis)`. Every failure is `fmt.Errorf("%w: %q for %s", ErrBadFileName, name, rc.name)`.

- [ ] **Step 4: Run to verify they pass**
  Run: `go build ./... && go vet ./... && go test -race ./...`
  Expected: all pass.

- [ ] **Step 5: Commit**
  ```bash
  git add timeprovider.go timeprovider_test.go rollcycle_names.go rollcycle_names_test.go
  git commit -m "feat: current cycle, cycle file names, and time provider"
  ```
