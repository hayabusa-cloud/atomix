# atomix

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/atomix.svg)](https://pkg.go.dev/code.hybscloud.com/atomix)
[![Go Report Card](https://goreportcard.com/badge/github.com/hayabusa-cloud/atomix)](https://goreportcard.com/report/github.com/hayabusa-cloud/atomix)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/atomix/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/atomix)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

**Languages:** English | [简体中文](README.zh-CN.md) | [日本語](README.ja.md) | [Español](README.es.md) | [Français](README.fr.md)

Atomic operations with explicit memory ordering for Go.

## Overview

Go's `sync/atomic` provides atomic operations with sequential consistency. This library exposes C++11/C11 memory model orderings (Relaxed, Acquire, Release, AcqRel) through architecture-specific implementations.

```go
import "code.hybscloud.com/atomix"

var counter atomix.Int64

// Method-based API with ordering suffix
counter.AddRelaxed(1)    // Relaxed: no synchronization
counter.Add(1)           // AcqRel: default RMW ordering

// Pointer-based API for raw memory
var flags int32
atomix.Relaxed.StoreInt32(&flags, 1)
val := atomix.Acquire.LoadInt32(&flags)
```

## Installation

```bash
go get code.hybscloud.com/atomix
```

**Requirements:** Go 1.27+

## Memory Ordering

The library implements four orderings from the C++11 memory model:

| Ordering | Semantics |
|----------|-----------|
| **Relaxed** | Atomicity only. No synchronization or ordering constraints. |
| **Acquire** | Subsequent reads/writes cannot be reordered before this load. Pairs with Release stores. |
| **Release** | Publishes prior writes to an acquiring reader. Also orders prior reads, except for default arm64 128-bit stores. |
| **AcqRel** | Combines Acquire and Release semantics. For read-modify-write operations. |

### Ordering Selection

Methods without an ordering suffix guarantee at least the following orderings.
- Load operations: Relaxed
- Store operations: Relaxed
- Read-modify-write operations: AcqRel

Use `StoreRelease` and `LoadAcquire` to publish data between goroutines. On arm64, `Uint64.LoadRelaxed` uses `LDR` and `Uint64.LoadAcquire` uses `LDAR`.

### Ordering Selection Matrix

| Use Case | Ordering | Rationale |
|----------|----------|-----------|
| Statistics counters | Relaxed | No synchronization needed; eventual consistency acceptable |
| Reference counting | AcqRel | Ensures visibility of object state before deallocation |
| Producer-consumer flags | Release/Acquire | Producer releases data, consumer acquires |
| Spinlock acquire | Acquire | Critical section reads must see prior writes |
| Spinlock release | Release | Critical section writes must complete before unlock |
| Sequence locks | AcqRel | Both directions need ordering |

## Types

### Value Types

| Type | Size | Description |
|------|------|-------------|
| `Bool` | 4 bytes | Atomic boolean (backed by uint32) |
| `Int32`, `Uint32` | 4 bytes | 32-bit integers |
| `Int64`, `Uint64` | 8 bytes | 64-bit integers |
| `Uintptr` | 8 bytes | Pointer-sized integer |
| `Pointer[T]` | 8 bytes | Generic atomic pointer |
| `Int128`, `Uint128` | 16 bytes | 128-bit integers (requires 16-byte alignment) |

Use `Pointer[T]` for Go references. It keeps the target reachable and provides sequential consistency even with a `Relaxed` suffix.

### Padded Types

Padded variants (`Int64Padded`, `Uint64Padded`, etc.) occupy a full cache line (64 bytes) to prevent false sharing when multiple atomic variables are accessed by different CPU cores.

```go
// Without padding: variables may share cache line, causing contention
var a, b atomix.Int64  // May be adjacent in memory

// With padding: each variable occupies its own cache line
var a, b atomix.Int64Padded  // 64-byte separation guaranteed
```

## Operations

| Operation | Returns | Description |
|-----------|---------|-------------|
| `Load` | value | Atomic read |
| `Store` | — | Atomic write |
| `Swap` | old value | Atomic exchange |
| `CompareAndSwap` | bool | Returns true if exchange occurred |
| `CompareExchange` | old value | Returns previous value regardless of success |
| `Add`, `Sub` | new value | Atomic arithmetic |
| `Inc`, `Dec` | new value | Atomic increment/decrement by 1 |
| `And`, `Or`, `Xor` | old value | Atomic bitwise operations |
| `Max`, `Min` | old value | Atomic maximum/minimum |

**Return value semantics:** Wrapper Add/Sub/Inc/Dec and pointer-based 32/64/uintptr Add/Sub return the **new** value. Pointer-based `MemoryOrder.AddInt128` and `MemoryOrder.AddUint128` return the **old** value. Swap/And/Or/Xor/Max/Min return the **old** value.

### CompareAndSwap vs CompareExchange

```go
// CompareAndSwap: returns success/failure
if v.CompareAndSwap(old, new) {
    // Success
}

// CompareExchange: returns previous value (enables CAS loops without separate Load)
for {
    old := v.Load()
    new := transform(old)
    if v.CompareExchange(old, new) == old {
        break  // Success
    }
}
```

## Pointer-Based API

For interoperation with memory-mapped regions, shared memory, or io_uring rings:

```go
var flags int32

atomix.Relaxed.StoreInt32(&flags, 1)
val := atomix.Acquire.LoadInt32(&flags)
atomix.Release.CompareAndSwapInt32(&flags, 0, 1)
```

The pointer-based API operates on raw `*int32`, `*int64`, etc., rather than wrapper types. This is useful when atomic variables cannot use wrapper types (e.g., fields in kernel-shared structures).

`MemoryOrder` methods on `*unsafe.Pointer` can bypass the GC write barrier. Keep each target alive at a stable address independently of the slot while stored and until all readers finish using it. Every update, including clearing the slot, must be safe without a write barrier.

## 128-bit Operations

128-bit atomics require 16-byte alignment. Use placement helpers for shared memory:

```go
buf := make([]byte, 32)
_, ptr := atomix.PlaceAlignedUint128(buf, 0)
ptr.Store(lo, hi)

var v atomix.Uint128  // Ensure this variable is placed at a 16-byte aligned address
v.Store(lo, hi)
```

| Architecture | 128-bit Implementation |
|--------------|------------------------|
| amd64 | `LOCK CMPXCHG16B` |
| arm64 | `LDP`/`STP` and `CASP` |
| riscv64, loong64 | Low-word LR/SC on riscv64 or LL/SC on loong64; not true 128-bit atomicity |

On riscv64 and loong64, 128-bit `SwapAcquire`, `SwapRelease`, and `SwapAcqRel` alias the relaxed low-word swap path; use a separate 32/64-bit synchronization primitive or external synchronization when acquire/release publication is required.

**Note:** 128-bit atomics are primarily useful for double-word CAS patterns (e.g., lock-free data structures with version counters).

## Architecture Implementation

### x86-64 (TSO)

x86-64 provides Total Store Ordering (TSO), a strong memory model where:
- All loads have implicit acquire semantics
- All stores have implicit release semantics
- Store-load ordering requires explicit barrier (MFENCE) or locked instruction

Consequently, all ordering variants compile to identical machine code on x86-64. The primary role of explicit ordering on x86-64 is documentation and portability.

| Operation | Instruction | Notes |
|-----------|-------------|-------|
| Load | `MOV` | Plain memory access |
| Store | `MOV` | Plain memory access |
| Add | `LOCK XADD` | Instruction returns old operand; Add APIs that promise new values compute them after the instruction |
| Swap | `XCHG` | Implicit LOCK |
| CAS | `LOCK CMPXCHG` | |
| And/Or/Xor | `LOCK CMPXCHG` loop | Returns old value via CAS loop |
| CAS128 | `LOCK CMPXCHG16B` | |

Load and Store are implemented in pure Go for compiler inlining.

### ARM64 (Weakly Ordered)

arm64 uses LSE instructions for 32/64-bit atomics. The suffix specifies the ordering.

**Suffix meanings:** No suffix = Relaxed, `A` = Acquire, `L` = Release, `AL` = Acquire-Release

| Operation | Relaxed | Acquire | Release | AcqRel |
|-----------|---------|---------|---------|--------|
| Load | `LDR` | `LDAR` | — | — |
| Store | `STR` | — | `STLR` | — |
| Add | `LDADD` | `LDADDA` | `LDADDL` | `LDADDAL` |
| CAS | `CAS` | `CASA` | `CASL` | `CASAL` |
| Swap | `SWP` | `SWPA` | `SWPL` | `SWPAL` |
| And | `LDCLR`† | `LDCLRA` | `LDCLRL` | `LDCLRAL` |
| Or | `LDSET` | `LDSETA` | `LDSETL` | `LDSETAL` |
| Xor | `LDEOR` | `LDEORA` | `LDEORL` | `LDEORAL` |

† `LDCLR` clears bits (AND with complement). To implement `And(mask)`, pass `~mask`.

Relaxed load/store are implemented in pure Go for inlining. Other orderings use assembly with LSE instructions.

#### 128-bit Operations

| Build Tag | Instructions | Target Hardware |
|-----------|--------------|-----------------|
| (default) | `LDP`/`STP`, `CASP` | ARMv8.4+ with LSE2 |
| `-tags=atomix_llsc` | `LDXP`/`STXP` | Older arm64 CPUs with LSE |

On the default path, aligned pair loads and stores require Normal memory with Inner and Outer Write-Back cacheability, as on the Go heap. A 128-bit release store publishes earlier writes with `DMB ISHST`. To order an earlier read before the store, use an acquire load for that read. The LL/SC path needs writable storage even for loads and failed compare-exchange.

### RISC-V 64-bit

RISC-V RVWMO (Weak Memory Ordering) uses explicit fence instructions:

| Operation | Implementation |
|-----------|----------------|
| Load Relaxed | `LD` |
| Load Acquire | `LD` + `FENCE R,RW` |
| Store Relaxed | `SD` |
| Store Release | `FENCE RW,W` + `SD` |
| RMW | `AMO` instructions with `.aq`/`.rl` modifiers |

128-bit operations use low-word LR/SC emulation and may exhibit torn reads.

### LoongArch 64-bit

LoongArch uses DBAR (data barrier) instructions:

| Operation | Implementation |
|-----------|----------------|
| Load Relaxed | `LD.D` |
| Load Acquire | `LD.D` + `DBAR` |
| Store Relaxed | `ST.D` |
| Store Release | `DBAR` + `ST.D` |
| RMW | `AM*_DB` instructions |

128-bit operations use low-word LL/SC emulation and may exhibit torn reads.

### Fallback

Unsupported architectures use `sync/atomic`, which provides sequential consistency. 128-bit operations on fallback architectures are **not atomic** (two separate 64-bit operations).

## Design Rationale

### Explicit Memory Ordering

1. **Instruction selection on weak architectures**: ARM64/RISC-V select different instructions based on ordering requirements
2. **Documentation**: Ordering suffix documents synchronization intent
3. **Portability**: Code explicitly specifies requirements rather than relying on architecture-specific guarantees
4. **Correctness**: Makes memory ordering decisions explicit and reviewable

### Comparison with sync/atomic

sync/atomic provides one sequentially consistent ordering for all operations:
- Single ordering contract across operations
- Portable behavior across Go architectures
- No per-operation ordering selection

atomix targets:
- Lock-free data structures
- Kernel or hardware interface interoperation (io_uring, shared memory)
- C/C++ ports that already carry explicit memory ordering
- ARM64/RISC-V paths where explicit ordering controls instruction selection

## Platform Support

| Platform | Implementation |
|----------|----------------|
| linux/amd64 | Native assembly |
| linux/arm64 | ARMv8.4+ with LSE2 by default |
| linux/riscv64 | Native assembly (128-bit emulated) |
| linux/loong64 | Native assembly (128-bit emulated) |
| darwin/amd64, darwin/arm64 | Native assembly |
| freebsd/amd64, freebsd/arm64 | Native assembly |
| Other | sync/atomic fallback |

## Compiler Intrinsics

atomix provides a customized Go compiler that emits inline atomic instructions instead of function calls. This transforms function calls into single CPU instructions, eliminating call overhead.

### Compiler Workflow

```bash
# Install the latest Atomix compiler, or export COMPILER_TAG to select a release
make install-compiler

# Build with intrinsics
make build

# Test with intrinsics (120s timeout)
make test

# Run benchmarks with a longer timeout
make bench

# Verify intrinsics are applied
make verify
```

### What the Compiler Does

The customized compiler adds SSA operations for atomix intrinsics:

| Operation | x86-64 | ARM64 |
|-----------|--------|-------|
| Load (Relaxed) | `MOV` | `LDR` |
| Load (Acquire) | `MOV` | `LDAR` |
| Store (Relaxed) | `MOV` | `STR` |
| Store (Release) | `MOV` | `STLR` |
| Add (AcqRel) | `LOCK XADD` | `LDADDAL` |
| CAS | `LOCK CMPXCHG` | `CASAL` |

**x86-64 TSO optimization:** Release stores use plain `MOV` instead of `XCHG`, leveraging x86-64's Total Store Ordering which provides implicit release semantics for all stores.

### Manual Compiler Setup

For a manual build, set `COMPILER_TAG` to the tag of a Go 1.27+ Atomix compiler release. [Compiler releases](https://github.com/hayabusa-cloud/go/releases)

```bash
# Clone the intrinsics compiler
sdk="$HOME/sdk/$COMPILER_TAG"
git clone --branch "$COMPILER_TAG" --depth 1 https://github.com/hayabusa-cloud/go.git "$sdk"

# Build the compiler
(cd "$sdk/src" && ./make.bash)

# Use for atomix
GOTOOLCHAIN=local GOROOT="$sdk" "$sdk/bin/go" build ./...
```

See [intrinsics.md](./intrinsics.md) for detailed implementation documentation.

## License

MIT — see [LICENSE](./LICENSE).

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com/)
