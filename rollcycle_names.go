package chroniclequeue

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrBadFileName is wrapped by every error ParseFileName returns.
var ErrBadFileName = errors.New("chroniclequeue: bad cycle file name")

const dayMillis = 24 * 60 * 60 * 1000

// Current returns the cycle containing nowMillis for a queue whose cycles start
// at epochMillis. Division truncates toward zero, as in Java.
func (rc *RollCycle) Current(nowMillis, epochMillis int64) int {
	return int((nowMillis - epochMillis) / rc.lengthMillis)
}

// nameEpoch floors the epoch to whole days exactly as Java's RollingResourcesCache.
func nameEpoch(epochMillis int64) int64 {
	mid := epochMillis % dayMillis
	if mid < 0 {
		return -dayMillis
	}
	return epochMillis - mid
}

// FileName returns the name, without extension, of the file holding cycle.
func (rc *RollCycle) FileName(cycle int, epochMillis int64) string {
	start := int64(cycle)*rc.lengthMillis + nameEpoch(epochMillis)
	return time.UnixMilli(start).UTC().Format(rc.layout) + rc.suffix
}

// ParseFileName returns the cycle of a file name (without extension) made by
// FileName. A name that does not belong to this roll cycle is an error
// wrapping ErrBadFileName.
func (rc *RollCycle) ParseFileName(name string, epochMillis int64) (int, error) {
	bad := fmt.Errorf("%w: %q for %s", ErrBadFileName, name, rc.name)
	rest, ok := strings.CutSuffix(name, rc.suffix)
	if !ok {
		return 0, bad
	}
	t, err := time.ParseInLocation(rc.layout, rest, time.UTC)
	if err != nil || t.Format(rc.layout) != rest {
		return 0, bad
	}
	offset := t.UnixMilli() - nameEpoch(epochMillis)
	if offset%rc.lengthMillis != 0 {
		return 0, bad
	}
	return int(offset / rc.lengthMillis), nil
}
