package chroniclequeue

import (
	"sync/atomic"
	"time"
)

// TimeProvider supplies the current time in milliseconds since the Unix epoch.
type TimeProvider interface {
	CurrentTimeMillis() int64
}

type systemTimeProvider struct{}

func (systemTimeProvider) CurrentTimeMillis() int64 { return time.Now().UnixMilli() }

// SystemTimeProvider reads the wall clock.
var SystemTimeProvider TimeProvider = systemTimeProvider{}

// SetTimeProvider is a TimeProvider whose time is set by hand. The zero value
// reads 0. It is safe for concurrent use.
type SetTimeProvider struct {
	millis atomic.Int64
}

// NewSetTimeProvider returns a SetTimeProvider reading millis.
func NewSetTimeProvider(millis int64) *SetTimeProvider {
	p := &SetTimeProvider{}
	p.millis.Store(millis)
	return p
}

// Set sets the time to millis.
func (p *SetTimeProvider) Set(millis int64) { p.millis.Store(millis) }

// Advance moves the time forward by d, truncated to whole milliseconds.
func (p *SetTimeProvider) Advance(d time.Duration) { p.millis.Add(d.Milliseconds()) }

// CurrentTimeMillis returns the time last set.
func (p *SetTimeProvider) CurrentTimeMillis() int64 { return p.millis.Load() }
