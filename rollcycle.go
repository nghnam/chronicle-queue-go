package chroniclequeue

import (
	"fmt"
	"math/bits"
	"time"
)

// MaxIndexCount is the largest index count a roll cycle may have.
const MaxIndexCount = 32 << 10

// RollCycle describes how a queue is split into cycle files and how an index
// packs a cycle number and a sequence within that cycle. Values are immutable.
type RollCycle struct {
	name         string
	layout       string // Go time layout of the cycle's start time in file names
	suffix       string // literal appended to the formatted time, never parsed as layout
	lengthMillis int64
	indexCount   int
	indexSpacing int
	defaultEpoch int64
	shift        uint
	mask         int64
	maxMessages  int64
}

// newRollCycle applies the arithmetic of Java's RollCycleArithmetic.
func newRollCycle(name, layout, suffix string, lengthMillis int64, indexCount, indexSpacing int, defaultEpoch int64) *RollCycle {
	count := nextPower2(indexCount, 8)
	if count > MaxIndexCount {
		panic(fmt.Sprintf("chroniclequeue: roll cycle %s: index count %d exceeds %d", name, count, MaxIndexCount))
	}
	spacing := nextPower2(indexSpacing, 1)
	shift := uint(max(32, log2(indexCount)*2+log2(indexSpacing)))
	mask := int64(1)<<shift - 1
	maxMessages := min(mask, int64(count)*int64(count)*int64(spacing))
	return &RollCycle{
		name:         name,
		layout:       layout,
		suffix:       suffix,
		lengthMillis: lengthMillis,
		indexCount:   count,
		indexSpacing: spacing,
		defaultEpoch: defaultEpoch,
		shift:        shift,
		mask:         mask,
		maxMessages:  maxMessages,
	}
}

// nextPower2 returns the smallest power of two >= n, and at least atLeast.
func nextPower2(n, atLeast int) int {
	if n <= atLeast {
		return atLeast
	}
	return 1 << bits.Len(uint(n-1))
}

// log2 is the floor of log2(n) for n > 0.
func log2(n int) int {
	return bits.Len(uint(n)) - 1
}

// The roll cycles of Chronicle Queue, in the order of Java's RollCycles.all().
var (
	FiveMinutely   = newRollCycle("FIVE_MINUTELY", "20060102-1504", "V", 5*60*1000, 2<<10, 256, 0)
	TenMinutely    = newRollCycle("TEN_MINUTELY", "20060102-1504", "X", 10*60*1000, 2<<10, 256, 0)
	TwentyMinutely = newRollCycle("TWENTY_MINUTELY", "20060102-1504", "XX", 20*60*1000, 2<<10, 256, 0)
	HalfHourly     = newRollCycle("HALF_HOURLY", "20060102-1504", "H", 30*60*1000, 2<<10, 256, 0)
	FastHourly     = newRollCycle("FAST_HOURLY", "20060102-15", "F", 60*60*1000, 4<<10, 256, 0)
	TwoHourly      = newRollCycle("TWO_HOURLY", "20060102-15", "II", 2*60*60*1000, 4<<10, 256, 0)
	FourHourly     = newRollCycle("FOUR_HOURLY", "20060102-15", "IV", 4*60*60*1000, 4<<10, 256, 0)
	SixHourly      = newRollCycle("SIX_HOURLY", "20060102-15", "VI", 6*60*60*1000, 4<<10, 256, 0)
	FastDaily      = newRollCycle("FAST_DAILY", "20060102", "F", 24*60*60*1000, 4<<10, 256, 0)
	Weekly         = newRollCycle("WEEKLY", "20060102", "W", 7*24*60*60*1000, 4<<10, 256, 3*24*60*60*1000)

	Minutely = newRollCycle("MINUTELY", "20060102-1504", "", 60*1000, 2<<10, 16, 0)
	Hourly   = newRollCycle("HOURLY", "20060102-15", "", 60*60*1000, 4<<10, 16, 0)
	Daily    = newRollCycle("DAILY", "20060102", "", 24*60*60*1000, 8<<10, 64, 0)

	LargeHourly = newRollCycle("LARGE_HOURLY", "20060102-15", "L", 60*60*1000, 8<<10, 64, 0)
	LargeDaily  = newRollCycle("LARGE_DAILY", "20060102", "L", 24*60*60*1000, 32<<10, 128, 0)
	XLargeDaily = newRollCycle("XLARGE_DAILY", "20060102", "X", 24*60*60*1000, 32<<10, 256, 0)
	HugeDaily   = newRollCycle("HUGE_DAILY", "20060102", "H", 24*60*60*1000, 32<<10, 1024, 0)

	SmallDaily         = newRollCycle("SMALL_DAILY", "20060102", "S", 24*60*60*1000, 8<<10, 8, 0)
	LargeHourlySparse  = newRollCycle("LARGE_HOURLY_SPARSE", "20060102-15", "LS", 60*60*1000, 4<<10, 1024, 0)
	LargeHourlyXSparse = newRollCycle("LARGE_HOURLY_XSPARSE", "20060102-15", "LX", 60*60*1000, 2<<10, 1<<20, 0)
	HugeDailyXSparse   = newRollCycle("HUGE_DAILY_XSPARSE", "20060102", "HX", 24*60*60*1000, 16<<10, 1<<20, 0)

	TestSecondly  = newRollCycle("TEST_SECONDLY", "20060102-150405", "T", 1000, 2<<10, 4, 0)
	Test4Secondly = newRollCycle("TEST4_SECONDLY", "20060102-150405", "T4", 1000, 32, 4, 0)
	TestHourly    = newRollCycle("TEST_HOURLY", "20060102-15", "T", 60*60*1000, 16, 4, 0)
	TestDaily     = newRollCycle("TEST_DAILY", "20060102", "T1", 24*60*60*1000, 8, 1, 0)
	Test2Daily    = newRollCycle("TEST2_DAILY", "20060102", "T2", 24*60*60*1000, 16, 2, 0)
	Test4Daily    = newRollCycle("TEST4_DAILY", "20060102", "T4", 24*60*60*1000, 32, 4, 0)
	Test8Daily    = newRollCycle("TEST8_DAILY", "20060102", "T8", 24*60*60*1000, 128, 8, 0)
)

// DefaultRollCycle is the roll cycle used when none is configured.
var DefaultRollCycle = FastDaily

var allRollCycles = []*RollCycle{
	FiveMinutely, TenMinutely, TwentyMinutely, HalfHourly, FastHourly, TwoHourly, FourHourly, SixHourly, FastDaily, Weekly,
	Minutely, Hourly, Daily,
	LargeHourly, LargeDaily, XLargeDaily, HugeDaily,
	SmallDaily, LargeHourlySparse, LargeHourlyXSparse, HugeDailyXSparse,
	TestSecondly, Test4Secondly, TestHourly, TestDaily, Test2Daily, Test4Daily, Test8Daily,
}

// AllRollCycles returns every roll cycle in catalogue order, in a fresh slice.
func AllRollCycles() []*RollCycle {
	return append([]*RollCycle(nil), allRollCycles...)
}

// RollCycleByName returns the roll cycle with the given Java name, e.g. "FAST_DAILY".
func RollCycleByName(name string) (*RollCycle, bool) {
	for _, rc := range allRollCycles {
		if rc.name == name {
			return rc, true
		}
	}
	return nil, false
}

// Name returns the Java name of the roll cycle, e.g. "FAST_DAILY".
func (rc *RollCycle) Name() string { return rc.name }

// LengthMillis returns the length of one cycle in milliseconds.
func (rc *RollCycle) LengthMillis() int64 { return rc.lengthMillis }

// Length returns the length of one cycle.
func (rc *RollCycle) Length() time.Duration { return time.Duration(rc.lengthMillis) * time.Millisecond }

// IndexCount returns the number of entries per index block (a power of two).
func (rc *RollCycle) IndexCount() int { return rc.indexCount }

// IndexSpacing returns how many messages one index entry covers (a power of two).
func (rc *RollCycle) IndexSpacing() int { return rc.indexSpacing }

// DefaultEpoch returns the epoch in milliseconds the cycle uses by default.
func (rc *RollCycle) DefaultEpoch() int64 { return rc.defaultEpoch }

// MaxMessagesPerCycle returns the largest number of messages one cycle can hold.
func (rc *RollCycle) MaxMessagesPerCycle() int64 { return rc.maxMessages }

// ToIndex packs a cycle and a sequence into an index. The sequence is masked.
func (rc *RollCycle) ToIndex(cycle int, sequence int64) int64 {
	return int64(cycle)<<rc.shift + sequence&rc.mask
}

// ToCycle returns the cycle part of an index.
func (rc *RollCycle) ToCycle(index int64) int { return int(index >> rc.shift) }

// ToSequence returns the sequence part of an index.
func (rc *RollCycle) ToSequence(index int64) int64 { return index & rc.mask }
