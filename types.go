// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package atomix

import "sync/atomic"

// Bool represents an atomic boolean.
//
// The zero value is false. Bool is safe for concurrent use.
// Must not be copied after first use.
type Bool struct {
	_ noCopy
	v uint32
}

// Int32 represents an atomic 32-bit signed integer.
//
// The zero value is 0. Int32 is safe for concurrent use.
// Must not be copied after first use.
type Int32 struct {
	_ noCopy
	v int32
}

// Uint32 represents an atomic 32-bit unsigned integer.
//
// The zero value is 0. Uint32 is safe for concurrent use.
// Must not be copied after first use.
type Uint32 struct {
	_ noCopy
	v uint32
}

// Int64 represents an atomic 64-bit signed integer.
//
// The zero value is 0. Align Int64 to 8 bytes, even on 32-bit systems.
// Must not be copied after first use.
type Int64 struct {
	_ noCopy
	v int64
}

// Uint64 represents an atomic 64-bit unsigned integer.
//
// The zero value is 0. Align Uint64 to 8 bytes, even on 32-bit systems.
// Must not be copied after first use.
type Uint64 struct {
	_ noCopy
	v uint64
}

// Uintptr represents an atomic pointer-sized unsigned integer.
//
// The zero value is 0. Uintptr is safe for concurrent use.
// Must not be copied after first use.
type Uintptr struct {
	_ noCopy
	v uintptr
}

// Pointer atomically stores a Go pointer and keeps its target reachable.
// All methods use [atomic.Pointer] and are sequentially consistent,
// including those with a Relaxed suffix.
//
// The zero value holds nil. A Pointer must not be copied after first use.
type Pointer[T any] struct {
	v atomic.Pointer[T]
}

// Int128 represents a 128-bit signed integer. Its zero value is 0.
// Use [PlaceAlignedInt128] for writable, 16-byte-aligned storage.
// Only supported amd64 and arm64 targets access the pair atomically.
// On other targets, synchronize concurrent access externally.
// An Int128 must not be copied after first use.
type Int128 struct {
	_ noCopy
	v [16]byte
}

// Uint128 represents a 128-bit unsigned integer. Its zero value is 0.
// Use [PlaceAlignedUint128] for writable, 16-byte-aligned storage.
// Only supported amd64 and arm64 targets access the pair atomically.
// On other targets, synchronize concurrent access externally.
// A Uint128 must not be copied after first use.
type Uint128 struct {
	_ noCopy
	v [16]byte
}
