package chroniclequeue

import (
	"sync"
	"testing"
	"time"
)

func TestSetTimeProvider(t *testing.T) {
	p := NewSetTimeProvider(1000)
	if got := p.CurrentTimeMillis(); got != 1000 {
		t.Fatalf("CurrentTimeMillis() = %d, want 1000", got)
	}
	p.Advance(2 * time.Second)
	if got := p.CurrentTimeMillis(); got != 3000 {
		t.Fatalf("after Advance(2s) = %d, want 3000", got)
	}
	p.Set(5)
	if got := p.CurrentTimeMillis(); got != 5 {
		t.Fatalf("after Set(5) = %d, want 5", got)
	}

	now := time.Now().UnixMilli()
	if got := SystemTimeProvider.CurrentTimeMillis(); got < now-1000 || got > now+1000 {
		t.Errorf("SystemTimeProvider = %d, not within 1s of %d", got, now)
	}

	var zero SetTimeProvider
	if got := zero.CurrentTimeMillis(); got != 0 {
		t.Errorf("zero value = %d, want 0", got)
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 1000 {
				p.Advance(time.Millisecond)
			}
		}()
	}
	wg.Wait()
	if got := p.CurrentTimeMillis(); got != 5+8000 {
		t.Errorf("after concurrent Advance = %d, want %d", got, 5+8000)
	}
}
