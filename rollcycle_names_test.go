package chroniclequeue

import (
	"errors"
	"testing"
	"time"
)

func TestFileName(t *testing.T) {
	tests := []struct {
		rc    *RollCycle
		cycle int
		epoch int64
		want  string
	}{
		{FastDaily, 20000, 0, "20241004F"},
		{FastHourly, 0, 0, "19700101-00F"},
		{FiveMinutely, 1, 0, "19700101-0005V"},
		{Test4Secondly, 61, 0, "19700101-000101T4"},
		{Daily, 20000, 0, "20241004"},
		{Weekly, 0, Weekly.DefaultEpoch(), "19700104W"},
	}
	for _, tt := range tests {
		if got := tt.rc.FileName(tt.cycle, tt.epoch); got != tt.want {
			t.Errorf("%s.FileName(%d, %d) = %q, want %q", tt.rc.Name(), tt.cycle, tt.epoch, got, tt.want)
		}
	}
}

func TestFileNameEpochFloor(t *testing.T) {
	if got := FastDaily.FileName(1, -3600000); got != "19700101F" {
		t.Errorf("FileName(1, -3600000) = %q, want 19700101F", got)
	}
	if got := FastDaily.FileName(1, 61200000); got != "19700102F" {
		t.Errorf("FileName(1, 61200000) = %q, want 19700102F", got)
	}
}

func TestFileNameRoundTrip(t *testing.T) {
	for _, rc := range AllRollCycles() {
		for _, e := range []int64{0, rc.DefaultEpoch(), 61200000} {
			for _, c := range []int{0, 1, 1000, 20801} {
				name := rc.FileName(c, e)
				got, err := rc.ParseFileName(name, e)
				if err != nil || got != c {
					t.Errorf("%s: ParseFileName(%q, %d) = %d, %v; want %d", rc.Name(), name, e, got, err, c)
				}
			}
		}
	}
}

func TestParseFileNameRejects(t *testing.T) {
	tests := []struct {
		rc    *RollCycle
		name  string
		epoch int64
	}{
		{FastDaily, "20241004", 0},
		{FastDaily, "20241004H", 0},
		{FastDaily, "20241004F.cqg", 0},
		{FastDaily, "2024100F", 0},
		{FastDaily, "20241004Fx", 0},
		{FastHourly, "20241004F", 0},
		{Weekly, "19700105W", Weekly.DefaultEpoch()},
		{Test4Daily, "", 0},
	}
	for _, tt := range tests {
		got, err := tt.rc.ParseFileName(tt.name, tt.epoch)
		if !errors.Is(err, ErrBadFileName) {
			t.Errorf("%s.ParseFileName(%q, %d) = %d, %v; want ErrBadFileName", tt.rc.Name(), tt.name, tt.epoch, got, err)
		}
	}
}

func TestCurrent(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC).UnixMilli()
	if got := FastDaily.Current(now, 0); got != 20801 {
		t.Errorf("Current(2026-12-14T12:00Z, 0) = %d, want 20801", got)
	}
	const epoch = 61200000
	before := time.Date(1970, 1, 2, 16, 59, 59, 999e6, time.UTC).UnixMilli()
	if got := FastDaily.Current(before, epoch); got != 0 {
		t.Errorf("Current(1970-01-02T16:59:59.999Z, 17h) = %d, want 0", got)
	}
	at := time.Date(1970, 1, 2, 17, 0, 0, 0, time.UTC).UnixMilli()
	if got := FastDaily.Current(at, epoch); got != 1 {
		t.Errorf("Current(1970-01-02T17:00Z, 17h) = %d, want 1", got)
	}
}

func TestCurrentBeforeEpoch(t *testing.T) {
	if got := FastDaily.Current(59940000, 61200000); got != 0 {
		t.Errorf("Current(59940000, 61200000) = %d, want 0", got)
	}
}
