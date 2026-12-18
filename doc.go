// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

// Package atomix provides atomic operations with explicit memory ordering.
//
// Use a relaxed update such as [Uint64.AddRelaxed] when the counter itself
// is the only information readers need. To publish a message, finish writing
// it before calling [Bool.StoreRelease]. A reader can use the message after
// [Bool.LoadAcquire] observes that store. Before reusing the storage, the
// writer must know that the reader has finished.
//
// Build this package and its callers with the [Atomix Go compiler] for
// Go 1.27 or later.
//
// # Memory ordering
//
// For integer and boolean values, Load and Store default to [Relaxed].
// Read-modify-write operations such as Add and Swap default to [AcqRel].
// A suffix selects the ordering for one operation.
//
//   - [Relaxed] makes the access atomic at supported widths.
//   - [Acquire] orders subsequent accesses after the operation.
//   - [Release] orders earlier accesses before the operation, subject to
//     the arm64 pair store restriction below.
//   - [AcqRel] combines both directions for a read-modify-write operation.
//
// Publish with an explicit release store. Max and Min can return after a
// relaxed load when no change is needed. The Atomix compiler can also turn
// constant updates such as Add(0) into loads.
//
// # Values and storage
//
// Use [Bool], [Int32], [Uint32], [Int64], [Uint64] and [Uintptr] for fields.
// The zero value is ready to use in suitably aligned storage. Never copy an
// atomic value after first use. Align 32-bit words to 4 bytes and 64-bit
// words to 8 bytes, even on 32-bit systems. In an array, padded variants
// such as [Uint64Padded] space values [CacheLineSize] bytes apart.
// Use [PlaceCacheAlignedUint64] to align the first counter as well.
//
// For Go references, [Pointer] keeps the target reachable. Every method is
// sequentially consistent, including methods with a Relaxed suffix. Publish
// immutable objects or synchronize later changes to their contents.
//
// Use [MemoryOrder] methods for existing fields in a shared layout. For
// example, a producer can publish a ring tail with [MemoryOrder.StoreUint32]
// on Release and a consumer can read it with [MemoryOrder.LoadUint32] on
// Acquire. Unknown orders fall back to Acquire for loads, Release for stores
// and AcqRel for updates. Raw pointer slots have additional lifetime and
// write barrier requirements. See [MemoryOrder].
//
// # Results
//
// CompareAndSwap reports success. CompareExchange returns the value it
// observed. If that value differs from the expected one, use it to decide
// whether to retry and recompute the proposed update.
//
// Add and Sub on typed values return the new value, as do Inc and Dec on
// 128-bit values. MemoryOrder additions return the new value for 32-bit,
// 64-bit and uintptr operands. [MemoryOrder.AddInt128] and
// [MemoryOrder.AddUint128] return the old pair. Swap, And, Or, Xor, Max and
// Min return the previous value.
//
// # 128-bit operations
//
// [Int128] and [Uint128] take and return the low word first. Use
// [PlaceAlignedInt128], [PlaceAlignedUint128] or [Allocator] to obtain
// writable, 16-byte-aligned storage. A standalone declaration does not
// guarantee 16-byte alignment. For a nonempty buffer and a given offset,
// [CanPlaceAligned16] reports whether the pair and any padding fit.
//
// Only amd64 with CMPXCHG16B and arm64 with the features below support
// atomic access to both words together. On riscv64 and loong64, the
// low-word LR/SC or LL/SC sequences can tear and all 128-bit swap variants
// use the relaxed path. Other fallback targets access two words separately.
// Synchronize concurrent access to the pair externally on these targets.
//
// # Arm64
//
// The default build requires LSE for CASP and LSE2 for aligned LDP and STP
// on Normal memory with Inner and Outer Write-Back cacheability, as on the
// Go heap. A 128-bit release store uses DMB ISHST to publish earlier writes.
// If a read must precede that store, use an acquire load for that read.
//
// On older arm64 CPUs with LSE, build with -tags=atomix_llsc. Loads and
// failed compare-exchanges can write the observed pair back.
//
// [Atomix Go compiler]: https://github.com/hayabusa-cloud/go/releases
package atomix
