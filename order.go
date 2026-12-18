// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package atomix

// MemoryOrder specifies the memory ordering constraint for atomic operations.
//
// MemoryOrder constants can be used as method receivers to perform atomic
// operations on raw pointers:
//
//	var tail uint32
//	atomix.Release.StoreUint32(&tail, 1)
//	n := atomix.Acquire.LoadUint32(&tail)
//
// Use these methods when a shared layout such as an io_uring ring
// already defines the field type.
//
// For Go references, use [Pointer]. Raw operations on *unsafe.Pointer can
// bypass escape analysis and GC write barriers. Keep each target alive at
// a stable address independently of the slot while stored and until all
// readers finish using it. Even clearing the slot must be safe without a
// GC write barrier.
//
// Align 32-bit words to 4 bytes, 64-bit words to 8 bytes and 128-bit pairs
// to 16 bytes. For a caller-provided buffer, use the placement helpers
// such as [PlaceAlignedUint128].
type MemoryOrder uint8

const (
	// Relaxed provides no ordering constraints; only atomicity is guaranteed.
	// Use for statistics counters and metrics that don't synchronize with
	// other memory operations.
	Relaxed MemoryOrder = iota

	// Acquire ensures subsequent operations cannot be reordered before the
	// atomic operation. Use when loading a pointer before dereferencing it.
	Acquire

	// Release orders prior accesses before the atomic operation. Default arm64
	// 128-bit stores order prior writes. See [Uint128.StoreRelease].
	Release

	// AcqRel combines Acquire and Release semantics. Use for read-modify-write
	// operations in lock-free data structures.
	AcqRel
)
