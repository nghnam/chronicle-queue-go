package chroniclequeue

import (
	"testing"
	"time"
)

func TestArithmetic(t *testing.T) {
	tests := []struct {
		rc        *RollCycle
		shift     uint
		max       int64
		count     int
		spacing   int
		checkSize bool
	}{
		{rc: FiveMinutely, shift: 32, max: 1073741824},
		{rc: FastDaily, shift: 32, max: 4294967295},
		{rc: HugeDaily, shift: 40, max: 1099511627775},
		{rc: TestDaily, shift: 32, max: 64, count: 8, spacing: 1, checkSize: true},
		{rc: HugeDailyXSparse, shift: 48, max: 281474976710655},
		{rc: LargeHourlyXSparse, shift: 42, max: 4398046511103},
		{rc: Minutely, shift: 32, max: 67108864},
		{rc: Daily, shift: 32, max: 4294967295},
		{rc: Test4Daily, shift: 32, max: 4096},
	}
	for _, tt := range tests {
		t.Run(tt.rc.Name(), func(t *testing.T) {
			if got := tt.rc.MaxMessagesPerCycle(); got != tt.max {
				t.Errorf("MaxMessagesPerCycle() = %d, want %d", got, tt.max)
			}
			if got, want := tt.rc.ToIndex(1, 0), int64(1)<<tt.shift; got != want {
				t.Errorf("ToIndex(1, 0) = %d, want %d (shift %d)", got, want, tt.shift)
			}
			if tt.checkSize {
				if got := tt.rc.IndexCount(); got != tt.count {
					t.Errorf("IndexCount() = %d, want %d", got, tt.count)
				}
				if got := tt.rc.IndexSpacing(); got != tt.spacing {
					t.Errorf("IndexSpacing() = %d, want %d", got, tt.spacing)
				}
			}
		})
	}
}

func TestIndexRoundTrip(t *testing.T) {
	for _, rc := range AllRollCycles() {
		for _, c := range []int{0, 1, 20801} {
			for _, s := range []int64{0, 1, rc.MaxMessagesPerCycle() - 1} {
				idx := rc.ToIndex(c, s)
				if got := rc.ToCycle(idx); got != c {
					t.Errorf("%s: ToCycle(ToIndex(%d, %d)) = %d", rc.Name(), c, s, got)
				}
				if got := rc.ToSequence(idx); got != s {
					t.Errorf("%s: ToSequence(ToIndex(%d, %d)) = %d", rc.Name(), c, s, got)
				}
			}
		}
	}
}

func TestToIndexMasksSequence(t *testing.T) {
	if got, want := FastDaily.ToIndex(5, 1<<32+7), FastDaily.ToIndex(5, 7); got != want {
		t.Errorf("ToIndex(5, 1<<32+7) = %d, want %d", got, want)
	}
}

func TestCatalogue(t *testing.T) {
	all := AllRollCycles()
	if len(all) != 28 {
		t.Fatalf("len(AllRollCycles()) = %d, want 28", len(all))
	}
	if all[0] != FiveMinutely {
		t.Errorf("first = %s, want FIVE_MINUTELY", all[0].Name())
	}
	if all[len(all)-1] != Test8Daily {
		t.Errorf("last = %s, want TEST8_DAILY", all[len(all)-1].Name())
	}
	seen := map[string]bool{}
	for _, rc := range all {
		if seen[rc.Name()] {
			t.Errorf("duplicate name %s", rc.Name())
		}
		seen[rc.Name()] = true
	}
	if rc, ok := RollCycleByName("FAST_DAILY"); rc != FastDaily || !ok {
		t.Errorf("RollCycleByName(FAST_DAILY) = %v, %v", rc, ok)
	}
	if rc, ok := RollCycleByName("NOPE"); rc != nil || ok {
		t.Errorf("RollCycleByName(NOPE) = %v, %v", rc, ok)
	}
	if DefaultRollCycle != FastDaily {
		t.Errorf("DefaultRollCycle = %s, want FAST_DAILY", DefaultRollCycle.Name())
	}
	if got := Weekly.DefaultEpoch(); got != 259200000 {
		t.Errorf("Weekly.DefaultEpoch() = %d", got)
	}
	if got := FastDaily.Length(); got != 24*time.Hour {
		t.Errorf("FastDaily.Length() = %v", got)
	}
	all[0] = nil
	if again := AllRollCycles(); again[0] != FiveMinutely {
		t.Errorf("mutating returned slice changed catalogue")
	}
}
