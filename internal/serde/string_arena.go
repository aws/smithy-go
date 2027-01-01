package serde

import "unsafe"

// ArenaPayloadFactor is the ratio at which we size string arenas to the payload
// (clamped by StringArenaMin/Max)
//
// We limit arenas to 4k but smaller payloads likely don't need it, so we size
// down (somewhat arbitrarily) until we hit the 512-byte floor at which we just
// don't arena.
const ArenaPayloadFactor = 4

// The size of a string arena is bounded, but not strictly by [min, max]:
//   - Attempting to set a capacity below MinArenaSize will have no effect as
//     beneath this limit it is not worth it. Calls to String with a capacity below
//     this boundary will simply allocate.
//   - An arena block WILL be capped at MaxArenaSize. String uses at most one
//     block per document. StringN may start more blocks, but starts none once
//     the document's blocks hold MaxArenaBudget bytes, so they hold less than
//     MaxArenaBudget+MaxArenaSize.
const (
	MinArenaSize   = 128
	MaxArenaSize   = 4096
	MaxArenaBudget = 4 * MaxArenaSize
)

// StringArena batches many small string allocations into one block.
//
// You MUST call Reset with the desired capacity before use. Failure to do so
// will mean any calls to String will simply allocate and you won't get the
// performance benefit of the arena.
type StringArena struct {
	buf []byte
	cap int

	// for StringN: the longest string that may start a new block, and the
	// bytes left before StringN stops starting blocks in this document
	limit  int
	budget int
}

// Reset prepares the arena for a new document, sizing its next block to cap.
func (a *StringArena) Reset(cap int) {
	if cap > MaxArenaSize {
		cap = MaxArenaSize
	}
	a.buf = nil
	a.cap = cap
	a.limit = 0
	if cap >= MinArenaSize {
		a.limit = cap
	}
	a.budget = MaxArenaBudget
}

// String attempts to intern a copy of b in the arena, returning a string slice
// for it.
//
// If the arena is at capacity, it will just allocate a new string.
func (a *StringArena) String(b []byte) string {
	if len(b) == 0 {
		return ""
	}

	if a.buf == nil { // lazy init, there might be no strings at all
		if a.cap < MinArenaSize || len(b) > a.cap {
			return string(b) // "not worth it" fallback
		}

		a.buf = make([]byte, 0, a.cap)
	}

	if len(b) > cap(a.buf)-len(a.buf) {
		return string(b) // "over budget" fallback
	}

	off := len(a.buf)
	a.buf = append(a.buf, b...)
	return unsafe.String(&a.buf[off], len(b))
}

// StringN is String, except that when the current block is full it starts a
// new one instead of allocating b on its own. rest bounds the string bytes
// still to come in the document after b (for example, the unread payload
// length) and caps the block's size.
//
// Blocks after the first are only started for strings of at most a quarter of
// a block, so that a large string does not strand the rest of its block, and
// no block is started once the document's blocks hold MaxArenaBudget bytes, so
// that a caller keeping a few strings from a large document retains a bounded
// amount of memory. Past either limit, b is allocated on its own.
func (a *StringArena) StringN(b []byte, rest int) string {
	if len(b) > cap(a.buf)-len(a.buf) {
		if len(b) > a.limit {
			return string(b)
		}
		size := min(a.cap, len(b)+rest)
		a.budget -= size
		a.limit = min(a.cap>>2, a.budget)
		a.buf = make([]byte, 0, size)
	}

	// an empty b never starts a block, so this may slice a nil or full block
	off := len(a.buf)
	a.buf = append(a.buf, b...)
	return unsafe.String(unsafe.SliceData(a.buf[off:]), len(b))
}

// UnsafeString returns b as a string without copying it. The result aliases b,
// so it must not be retained or used after b changes. It exists for lookups,
// such as Schema.Member, that only read their argument.
func UnsafeString(b []byte) string {
	return unsafe.String(unsafe.SliceData(b), len(b))
}
