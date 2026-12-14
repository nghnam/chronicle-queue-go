package record

import (
	"encoding/binary"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func TestPositions(t *testing.T) {
	for _, c := range []struct {
		name      string
		got, want int64
	}{
		{"First(0)", First(0), 4},
		{"First(4)", First(4), 4},
		{"First(5)", First(5), 12},
		{"First(64)", First(64), 68},
		{"Next(4,0)", Next(4, 0), 12},
		{"Next(4,1)", Next(4, 1), 12},
		{"Next(4,4)", Next(4, 4), 12},
		{"Next(4,5)", Next(4, 5), 20},
		{"Next(12,8)", Next(12, 8), 28},
	} {
		if c.got != c.want {
			t.Errorf("%s = %d, want %d", c.name, c.got, c.want)
		}
	}
	for _, p := range []int64{4, 12} {
		if !Valid(p) {
			t.Errorf("Valid(%d) = false", p)
		}
	}
	for _, p := range []int64{8, 6} {
		if Valid(p) {
			t.Errorf("Valid(%d) = true", p)
		}
	}
	for n := 1; n <= 64; n++ {
		next := Next(4, n)
		if !Valid(next) || next < 4+4+int64(n) {
			t.Errorf("Next(4, %d) = %d: invalid or overlaps payload", n, next)
		}
	}
}

func expectLoad(t *testing.T, buf []byte, pos int64, wantState State, wantLen int, wantMeta bool) {
	t.Helper()
	s, n, m := Load(buf, pos)
	if s != wantState || n != wantLen || m != wantMeta {
		t.Errorf("Load(%d) = (%v, %d, %v), want (%v, %d, %v)", pos, s, n, m, wantState, wantLen, wantMeta)
	}
}

func TestWriteRead(t *testing.T) {
	buf := make([]byte, 1024)
	expectLoad(t, buf, 4, Empty, 0, false)
	ok, err := TryReserve(buf, 4, false)
	if !ok || err != nil {
		t.Fatalf("TryReserve = %v, %v", ok, err)
	}
	expectLoad(t, buf, 4, InProgress, 0, false)
	copy(Payload(buf, 4, 5), "hello")
	if err := Publish(buf, 4, 5, false); err != nil {
		t.Fatal(err)
	}
	expectLoad(t, buf, 4, Ready, 5, false)
	if got := string(Payload(buf, 4, 5)); got != "hello" {
		t.Errorf("Payload = %q", got)
	}
	if ok, _ := TryReserve(buf, 4, false); ok {
		t.Error("second TryReserve = true")
	}

	meta := Next(4, 5)
	if ok, err := TryReserve(buf, meta, true); !ok || err != nil {
		t.Fatalf("TryReserve meta = %v, %v", ok, err)
	}
	expectLoad(t, buf, meta, InProgress, 0, false)
	if err := Publish(buf, meta, 0, true); err != nil {
		t.Fatal(err)
	}
	expectLoad(t, buf, meta, Ready, 0, true)
}

func TestEOF(t *testing.T) {
	buf := make([]byte, 64)
	if !TryWriteEOF(buf, 4) {
		t.Fatal("TryWriteEOF on empty = false")
	}
	expectLoad(t, buf, 4, EOF, 0, false)
	if ok, _ := TryReserve(buf, 4, false); ok {
		t.Error("TryReserve on EOF = true")
	}
	if ok, _ := TryReserve(buf, 12, false); !ok {
		t.Fatal("TryReserve = false")
	}
	if TryWriteEOF(buf, 12) {
		t.Error("TryWriteEOF on reserved = true")
	}
}

func TestPublishRejects(t *testing.T) {
	buf := make([]byte, 64)
	if ok, _ := TryReserve(buf, 4, false); !ok {
		t.Fatal("TryReserve = false")
	}
	if err := Publish(buf, 4, 0, false); !errors.Is(err, ErrEmpty) {
		t.Errorf("empty data payload: %v, want ErrEmpty", err)
	}
	expectLoad(t, buf, 4, InProgress, 0, false)
	if err := Publish(buf, 4, int(LengthMask)+1, false); !errors.Is(err, ErrTooLarge) {
		t.Errorf("oversize payload: %v, want ErrTooLarge", err)
	}
	expectLoad(t, buf, 4, InProgress, 0, false)
}

func TestReserveRejectsMisaligned(t *testing.T) {
	buf := make([]byte, 64)
	if ok, err := TryReserve(buf, 8, false); ok || !errors.Is(err, ErrMisaligned) {
		t.Errorf("TryReserve(8) = %v, %v; want false, ErrMisaligned", ok, err)
	}
	if err := Publish(buf, 6, 1, false); !errors.Is(err, ErrMisaligned) {
		t.Errorf("Publish(6) = %v, want ErrMisaligned", err)
	}
	expectLoad(t, buf, 4, Empty, 0, false)
}

func TestConcurrentReserveOneWinner(t *testing.T) {
	const goroutines, rounds = 16, 1000
	buf := make([]byte, rounds*8+8)
	for r := 0; r < rounds; r++ {
		pos := 4 + int64(r)*8
		var wins atomic.Int32
		var start, done sync.WaitGroup
		start.Add(1)
		for g := 0; g < goroutines; g++ {
			done.Add(1)
			go func() {
				defer done.Done()
				start.Wait()
				ok, err := TryReserve(buf, pos, false)
				if err != nil {
					t.Error(err)
				}
				if ok {
					wins.Add(1)
				}
			}()
		}
		start.Done()
		done.Wait()
		if w := wins.Load(); w != 1 {
			t.Fatalf("round %d: %d winners, want 1", r, w)
		}
	}
}

func TestReaderSeesCompletePayload(t *testing.T) {
	const count = 10000
	buf := make([]byte, count*16+16)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		pos := First(0)
		for i := uint64(0); i < count; i++ {
			if ok, err := TryReserve(buf, pos, false); !ok || err != nil {
				t.Errorf("writer TryReserve(%d) = %v, %v", pos, ok, err)
				return
			}
			binary.LittleEndian.PutUint64(Payload(buf, pos, 8), i)
			if err := Publish(buf, pos, 8, false); err != nil {
				t.Error(err)
				return
			}
			pos = Next(pos, 8)
		}
	}()

	pos := First(0)
	for i := uint64(0); i < count; i++ {
		for {
			s, n, meta := Load(buf, pos)
			if s == Empty || s == InProgress {
				continue
			}
			if s != Ready || n != 8 || meta {
				t.Fatalf("record %d: Load = (%v, %d, %v)", i, s, n, meta)
			}
			break
		}
		if got := binary.LittleEndian.Uint64(Payload(buf, pos, 8)); got != i {
			t.Fatalf("record %d: payload %d", i, got)
		}
		pos = Next(pos, 8)
	}
	wg.Wait()
}
