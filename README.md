# atomix

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/atomix.svg)](https://pkg.go.dev/code.hybscloud.com/atomix)
[![CI](https://github.com/hayabusa-cloud/atomix/actions/workflows/ci.yml/badge.svg)](https://github.com/hayabusa-cloud/atomix/actions/workflows/ci.yml)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/atomix/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/atomix)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Atomic operations with explicit memory ordering for Go.

**English** | [简体中文](./README.zh-CN.md) | [Español](./README.es.md) | [日本語](./README.ja.md) | [Français](./README.fr.md)

## Overview

`atomix` lets you choose the memory order of each atomic operation. The right order depends on which writes a reader needs to see when it observes an update.

For a [byte counter](#count-bytes), `AddRelaxed` is enough if only the total matters. To [publish a message](#publish-a-message), the writer sets a ready flag with `StoreRelease`. When `LoadAcquire` sees the flag set, the reader can safely read the message.

## Installation

Build `atomix` and its callers with the [Atomix Go compiler](https://github.com/hayabusa-cloud/go/releases) based on Go 1.27 or later. After [selecting the toolchain](#compiler-intrinsics), add `atomix` to your project.

```bash
go get code.hybscloud.com/atomix
```

## Usage

### Count bytes

Each call to `AddRelaxed` returns the running total. Here, adding 64 bytes and then another 128 gives `64` followed by `192`.

```go
var bytes atomix.Uint64
fmt.Println(bytes.AddRelaxed(64))
fmt.Println(bytes.AddRelaxed(128))
```

### Publish a message

The writer prepares `"ping"` before setting the ready flag. Two calls to `tryRead`, one before `StoreRelease` and one after, show how publication affects the reader.

```go
var message string
var ready atomix.Bool
tryRead := func() (string, bool) {
	if !ready.LoadAcquire() {
		return "", false
	}
	return message, true
}

message = "ping"
_, ok := tryRead()
fmt.Println(ok)

ready.StoreRelease(true)
fmt.Println(tryRead())
```

The first call reports `false` without reading `message`. On the second call, `LoadAcquire` observes the `true` written by `StoreRelease`, so `tryRead` returns the message and the program prints `ping true`.

This flag is sufficient for a single handoff. Before [reusing the same storage](agents/publication.md), the writer must also know that the reader has finished.

Run all six [examples](example_test.go) from the `atomix` module root.

```bash
go test -timeout=120s -run '^Example' -v .
```

## Memory ordering

Go’s [`sync/atomic`](https://go.dev/ref/mem#atomic) provides sequential consistency for all its operations. In `atomix`, you can specify the order of an individual operation with a suffix, as in `LoadAcquire` and `StoreRelease`.

For integers and booleans, `Load` and `Store` default to `Relaxed`. Read-modify-write operations such as `Add` and `Swap` default to `AcqRel`.

| Order | Guarantee |
|---|---|
| `Relaxed` | The access is atomic at a supported width and imposes no ordering on other accesses. |
| `Acquire` | Later accesses cannot move before this operation. |
| `Release` | Earlier accesses cannot move past this operation, subject to the [arm64 restriction on pair stores](#128-bit-operations). |
| `AcqRel` | A read-modify-write operation provides both acquire and release ordering. |

Use `StoreRelease` to publish data. An update that leaves the value unchanged may perform only a load. For example, `Max` and `Min` can return after a relaxed load, and the compiler can [fold constant updates](intrinsics.md#constant-folding) such as `Add(0)` into loads.

## Operations

Use `CompareAndSwap` when you only need to know whether the exchange succeeded. In a retry loop, `CompareExchange` lets you reuse the value it observed on a failed attempt.

| Operation | Result |
|---|---|
| `CompareAndSwap` | Whether the exchange succeeded |
| `CompareExchange` | Value observed on success or failure |
| `Swap`, `And`, `Or`, `Xor`, `Max`, `Min` | Previous value |
| Typed `Add` and `Sub`, plus `Inc` and `Dec` on 128-bit values | Updated value |
| `MemoryOrder` additions on 32-bit, 64-bit and `uintptr` fields | Updated value |
| `MemoryOrder.AddInt128` and `MemoryOrder.AddUint128` | Previous pair |

### Retry a reservation

The initial load finds two free slots. The call to `CompareAndSwap` simulates another caller taking one of them before the reservation loop begins. The exchange succeeds, so the program prints `true`.

```go
var free atomix.Uint32
free.Store(2)
want := free.Load()
fmt.Println(free.CompareAndSwap(2, 1))

for want != 0 {
	seen := free.CompareExchange(want, want-1)
	if seen == want {
		fmt.Println("remaining", want-1)
		break
	}
	fmt.Println("retry", seen)
	want = seen
}
```

The first `CompareExchange` expects `2` and finds `1`. The loop prints `retry 1` and uses the observed value to reserve the last slot without another load. It then prints `remaining 0`. If the loop observes zero, it exits before subtracting.

## Types

For individual fields, use `Bool`, `Int32`, `Uint32`, `Int64`, `Uint64`, or `Uintptr`. Each type’s zero value is ready to use in properly aligned storage. Align 32-bit words to 4 bytes and 64-bit words to 8 bytes, even on 32-bit systems. Never copy an atomic value after first use.

When different cores update adjacent counters, padding can reduce false sharing. In an array of `Uint64Padded`, counters are `CacheLineSize` bytes apart (64 bytes). Use `PlaceCacheAlignedUint64` to align the first counter as well.

### Go references

To share a configuration across goroutines, publish a pointer to an immutable snapshot. `Pointer[T]` uses `sync/atomic.Pointer[T]` to keep the object reachable. All its methods provide sequential consistency, including those with a `Relaxed` suffix.

```go
type Config struct{ Limit int }
var current atomix.Pointer[Config]
current.Store(&Config{Limit: 8})
snapshot := current.Load()

current.Store(&Config{Limit: 16})
fmt.Println(snapshot.Limit, current.Load().Limit)
```

Replacing the configuration leaves the reader’s snapshot intact. Its limit remains `8`, while a fresh load sees `16`. If you need to modify a published object, synchronize access to its fields separately.

## Pointer-based API

A shared ring buffer may already define its tail index as a `uint32`. The `MemoryOrder` methods let you access that field directly. Here the writer advances the tail after filling the first slot.

```go
var slots [2]uint32
var tail uint32
slots[0] = 42
atomix.Release.StoreUint32(&tail, 1)

n := atomix.Acquire.LoadUint32(&tail)
fmt.Println(slots[:n])
```

The reader sees a tail of `1`, so it reads only the first slot and prints `[42]`. The second slot is still unpublished.

Raw pointer fields require additional care. Operations on `*unsafe.Pointer` can bypass escape analysis and GC write barriers. Keep the target alive at a stable address independently of the slot until the pointer has been removed and all readers have finished using it. Every update, including clearing the slot, must be safe without a write barrier.

## 128-bit operations

`Uint128` and `Int128` take and return two 64-bit words, low word first. Both types require writable storage aligned to 16 bytes. Go does not guarantee this alignment for a standalone variable, so the example uses `PlaceAlignedUint128`. The 31-byte buffer accommodates the pair and up to 15 bytes of padding.

```go
buf := make([]byte, 31)
_, v := atomix.PlaceAlignedUint128(buf, 0)
v.Store(^uint64(0), 0)

fmt.Println(v.Add(1, 0))
fmt.Println(atomix.Relaxed.AddUint128(v, 1, 0))
fmt.Println(v.Load())
```

Both additions print `0 1` for different reasons. `v.Add` carries into the high word and returns the updated pair. `AddUint128` returns the pair as it was before the second addition. The final `Load` shows that the pair now holds `1 1`.

Whether concurrent readers can load both words atomically depends on the target architecture.

| Target | Concurrent access to both words |
|---|---|
| amd64 | Atomic with `CMPXCHG16B`. |
| arm64 | The default path requires LSE for `CASP` and LSE2 for aligned `LDP`/`STP` on Normal memory with Inner and Outer Write-Back cacheability, as on the Go heap. |
| arm64 with `-tags=atomix_llsc` | Requires LSE. Loads and failed comparisons can write the observed pair back. |
| riscv64, loong64 | Low-word LR/SC or LL/SC can leave the pair torn. All pair swaps use the relaxed path. Synchronize access to the pair externally. |
| Other targets | The fallback uses `sync/atomic` for scalar values and accesses the two words of a pair separately. Synchronize the pair externally. |

On default arm64 builds, a 128-bit release store uses `DMB ISHST` to publish earlier writes. If a read must precede that store, use an acquire load for the read.

## Compiler intrinsics

On Linux or WSL2, the installer builds the latest Atomix compiler using Go 1.27 or later. With `curl`, `tar`, and `shasum` installed, run these commands from the repository root.

```bash
make install-compiler
export GOROOT="$HOME/sdk/go-atomix"
export PATH="$GOROOT/bin:$PATH"
export GOTOOLCHAIN=local
go version
```

To install a specific release, export `COMPILER_TAG` before running `make install-compiler`, then set `GOROOT` to `"$HOME/sdk/$COMPILER_TAG"`.

Once the compiler is ready, `make build` runs `go vet` and builds the package. Use `make test` to run the tests with the race detector, `make verify` to inspect the generated assembly, and `make bench` to run the benchmarks.

The compiler inlines supported 32-bit, 64-bit and pointer-sized operations on amd64 and arm64 (Linux, macOS and FreeBSD). On Linux, riscv64 and loong64 use assembly routines. See the [instruction mapping](intrinsics.md#instruction-mapping) for how the compiler implements each order.

## License

[MIT](LICENSE).

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
