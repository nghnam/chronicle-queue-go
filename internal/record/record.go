// Package record implements the record framing protocol: each record starts
// with a 4-byte header word (as in Chronicle Wire) that a writer reserves with
// compare-and-swap from 0, then publishes once the payload is in place.
//
// Header positions are always 8k+4, so payloads start 8-byte aligned.
package record

import (
	"errors"
	"sync/atomic"
	"unsafe"
)

// Header word bits, same values as Java Wire.
const (
	NotComplete uint32 = 0x80000000
	MetaData    uint32 = 0x40000000
	LengthMask  uint32 = 0x3FFFFFFF
	EndOfData          = NotComplete | MetaData
)

// State is what a header word says about its record.
type State int

const (
	Empty      State = iota // nothing written here yet (header 0)
	InProgress              // reserved, payload being written
	Ready                   // published; length and meta bit are valid
	EOF                     // end of cycle marker
)

var (
	// ErrMisaligned reports a header position that is not 8k+4.
	ErrMisaligned = errors.New("record: header position is not 8k+4")
	// ErrEmpty reports a data record with an empty payload, whose header
	// would read as "nothing written".
	ErrEmpty = errors.New("record: data record payload is empty")
	// ErrTooLarge reports a payload longer than LengthMask.
	ErrTooLarge = errors.New("record: payload longer than LengthMask")
)

const headerSize = 4

// Valid reports whether pos is a valid header position (pos % 8 == 4).
func Valid(pos int64) bool { return pos >= 0 && pos%8 == 4 }

// First returns the smallest valid header position >= dataStart.
func First(dataStart int64) int64 { return alignUp(dataStart+headerSize, 8) - headerSize }

// Next returns the position of the header following the record at pos.
func Next(pos int64, payloadLen int) int64 {
	return alignUp(pos+headerSize+int64(payloadLen)+headerSize, 8) - headerSize
}

func alignUp(n, a int64) int64 { return (n + a - 1) / a * a }

func header(buf []byte, pos int64) *uint32 {
	w := buf[pos : pos+headerSize : pos+headerSize]
	return (*uint32)(unsafe.Pointer(&w[0]))
}

// TryReserve claims the header at pos by CAS from 0 to NotComplete. It returns
// false if the header is already taken.
//
// The meta bit is not set while in progress, even when meta is true:
// NotComplete|MetaData is EndOfData, so a reserved metadata record would read
// as end of cycle. Publish sets the meta bit.
func TryReserve(buf []byte, pos int64, meta bool) (bool, error) {
	if !Valid(pos) {
		return false, ErrMisaligned
	}
	return atomic.CompareAndSwapUint32(header(buf, pos), 0, NotComplete), nil
}

// Publish stores the payload length (with MetaData if meta), clearing
// NotComplete. The caller has already copied the payload to Payload(...).
func Publish(buf []byte, pos int64, payloadLen int, meta bool) error {
	if !Valid(pos) {
		return ErrMisaligned
	}
	if payloadLen < 0 || int64(payloadLen) > int64(LengthMask) {
		return ErrTooLarge
	}
	h := uint32(payloadLen)
	if meta {
		h |= MetaData
	} else if payloadLen == 0 {
		return ErrEmpty
	}
	atomic.StoreUint32(header(buf, pos), h)
	return nil
}

// TryWriteEOF marks end of cycle at pos by CAS from 0 to EndOfData.
func TryWriteEOF(buf []byte, pos int64) bool {
	if !Valid(pos) {
		return false
	}
	return atomic.CompareAndSwapUint32(header(buf, pos), 0, EndOfData)
}

// Load reads the header at pos atomically.
func Load(buf []byte, pos int64) (state State, payloadLen int, meta bool) {
	h := atomic.LoadUint32(header(buf, pos))
	switch {
	case h == 0:
		return Empty, 0, false
	case h == EndOfData:
		return EOF, 0, false
	case h&NotComplete != 0:
		return InProgress, 0, false
	default:
		return Ready, int(h & LengthMask), h&MetaData != 0
	}
}

// Payload returns the payload bytes of the record at pos, without copying.
func Payload(buf []byte, pos int64, payloadLen int) []byte {
	start := pos + headerSize
	return buf[start : start+int64(payloadLen)]
}
