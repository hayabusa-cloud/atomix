# Compiler Intrinsics

The [Atomix Go compiler](README.md#compiler-intrinsics) recognizes direct calls to supported functions in `code.hybscloud.com/atomix/internal/arch`. On amd64 and arm64 it lowers 32-bit, 64-bit and pointer-sized operations to inline instructions. On riscv64 and loong64 these operations use assembly routines. The compiler leaves [128-bit operations](README.md#128-bit-operations) to the package.

An ordering suffix states the guarantee a caller can use. The selected instructions may provide stronger ordering. For example, `Uint64.AddRelaxed` currently uses `LDADDAL` on arm64. Use [release and acquire](README.md#publish-a-message) to communicate readiness explicitly.

The pointer intrinsics below apply to raw [`MemoryOrder` methods](README.md#pointer-based-api). For Go references, `Pointer[T]` uses `sync/atomic.Pointer[T]`.

## Instruction Mapping

### ARM64 (LSE)

**Status: Intrinsified (LSE baseline)**

ARM64 Large System Extensions provide atomic instructions with explicit memory ordering suffixes. The table below is the ISA-level instruction family; the current atomix ARM64 intrinsics path is described under [Known Limitation: ARM64 RMW Over-Ordering](#known-limitation-arm64-rmw-over-ordering).

| Operation | Relaxed | Acquire | Release | AcqRel |
|-----------|---------|---------|---------|--------|
| Load | `LDR` | `LDAR` | — | — |
| Store | `STR` | — | `STLR` | — |
| Add | `LDADD` | `LDADDA` | `LDADDL` | `LDADDAL` |
| CAS | `CAS` | `CASA` | `CASL` | `CASAL` |
| Swap | `SWP` | `SWPA` | `SWPL` | `SWPAL` |
| And | `LDCLR` † | `LDCLRA` † | `LDCLRL` † | `LDCLRAL` † |
| Or | `LDSET` | `LDSETA` | `LDSETL` | `LDSETAL` |
| Xor | `LDEOR` | `LDEORA` | `LDEORL` | `LDEORAL` |

† **And operation note:** `LDCLR` clears bits: `old = *addr; *addr = old & ~operand`. To implement `And(mask)`, pass `~mask` to LDCLR.

**Suffix meanings:**
- No suffix: Relaxed (no ordering)
- `A`: Acquire (load ordering)
- `L`: Release (store ordering)
- `AL`: Acquire-Release (full RMW ordering)

Load and store intrinsics use the ordering-specific forms above. Current branchless ARM64 LSE intrinsics for `Swap`, `CAS`, `Add`, `And`, `Or`, and `Xor` intentionally emit the `AL` form for every requested ordering. `CAX` uses a direct compare-and-exchange SSA path and lowers to the backend LL/SC sequence on ARM64.

`LDADD` returns the previous value. When the caller uses the updated total from a scalar `Add`, the compiler computes `old + delta`. `Swap`, `And`, `Or` and `Xor` return the previous value directly.

**sync/atomic comparison:** Go's sync/atomic exposes one sequentially consistent contract. atomix exposes explicit per-ordering operations.

### x86-64 (TSO)

**Status: Intrinsified (TSO)**

On x86-64, Total Store Ordering lets the compiler use the same instructions for relaxed and acquire loads and for relaxed and release stores.

| Operation | Instruction | Notes |
|-----------|-------------|-------|
| Load | `MOV` | Implicit acquire |
| Store | `MOV` | Implicit release |
| Add | `LOCK XADD` | Instruction returns old operand; Add APIs compute new-value returns after the instruction |
| CAS | `LOCK CMPXCHG` | RAX = expected |
| Swap | `XCHG` | Implicit LOCK |
| And | `LOCK CMPXCHG` loop | CAS loop returns old value ‡ |
| Or | `LOCK CMPXCHG` loop | CAS loop returns old value ‡ |
| Xor | `LOCK CMPXCHG` loop | CAS loop returns old value ‡ |
| CAS128 | `LOCK CMPXCHG16B` | Assembly stub (not yet intrinsified) |

‡ **Bitwise ops note:** x86 `LOCK AND/OR/XOR` modify memory but don't return the old value. atomix requires old value return, so the implementation uses a `LOCK CMPXCHG` CAS loop: load current value, compute bitwise result, attempt CAS, retry on failure.

**Return value note:** `LOCK XADD` returns the **old** value. atomix's `Add` returns the **new** value, so the intrinsic must compute `new = old + delta` after the instruction.

### RISC-V (RVWMO)

**Status: Assembly stubs (not yet intrinsified)**

The [riscv64 routines](internal/arch/asm_riscv64.s) share the same read-modify-write sequence across orderings. Go’s assembler sets the acquire and release bits for the AMO instructions. These are the 64-bit forms.

| Operation | Instructions |
|---|---|
| Load | `LD`, followed by `FENCE` for acquire |
| Store | `SD`, preceded by `FENCE` for release |
| Add | `AMOADD.D.AQRL` followed by addition to return the new total |
| Swap | `AMOSWAP.D.AQRL` |
| And, Or, Xor | `AMOAND.D.AQRL`, `AMOOR.D.AQRL`, `AMOXOR.D.AQRL` |
| Compare and swap or exchange | `LR.D.AQ` and, on a match, `SC.D.RL` |

### LoongArch

**Status: Assembly stubs (not yet intrinsified)**

The [loong64 routines](internal/arch/asm_loong64.s) use the barrier forms of atomic add and swap even for relaxed operations. Ordered add and swap also issue `DBAR` before the update for release and after it for acquire.

| Operation | Relaxed | Acquire | Release | AcqRel |
|-----------|---------|---------|---------|--------|
| Load | `LD.D` | `LD.D` + `DBAR` | — | — |
| Store | `ST.D` | — | `DBAR` + `ST.D` | — |
| Add | `AMADD_DB.D` | `AMADD_DB.D` + `DBAR` | `DBAR` + `AMADD_DB.D` | Both barriers |
| Swap | `AMSWAP_DB.D` | `AMSWAP_DB.D` + `DBAR` | `DBAR` + `AMSWAP_DB.D` | Both barriers |
| And | `AMAND.D` | `AMAND_DB.D` | `AMAND_DB.D` | `AMAND_DB.D` |
| Or | `AMOR.D` | `AMOR_DB.D` | `AMOR_DB.D` | `AMOR_DB.D` |
| Xor | `AMXOR.D` | `AMXOR_DB.D` | `AMXOR_DB.D` | `AMXOR_DB.D` |
| CAS | `LL.D`/`SC.D` | + `DBAR` | + `DBAR` | + `DBAR` |

**Return value note:** AM* instructions return the **old** value. atomix's `Add` returns the **new** value, requiring post-instruction addition.

---

## Go Compiler SSA Pipeline

```
Source → AST → SSA (generic) → SSA (arch-specific) → Machine Code
                    ↓                   ↓                  ↓
             genericOps.go        AMD64Ops.go         amd64/ssa.go
                                  ARM64Ops.go         arm64/ssa.go
```

Intrinsics intercept at SSA generation, replacing `CALL` nodes with SSA operations that lower to specific instructions.

**Modified files** (relative to `src/cmd/compile/internal/`):

| File | Purpose |
|------|---------|
| `ssagen/intrinsics.go` | Function name → SSA operation mapping (310 `addF` registrations) |
| `ssagen/intrinsics_test.go` | Whitelist entries for intrinsified functions |
| `ssa/_gen/genericOps.go` | New generic SSA ops: CAX, Xor, relaxed load/store |
| `ssa/_gen/AMD64Ops.go` | New AMD64 ops: `MFENCE`, `CMPXCHGLlockValue`/`QlockValue`, `LoweredAtomicXor32`/`64` |
| `ssa/_gen/ARM64Ops.go` | New ARM64 ops: `LoweredAtomicCax`, `LoweredAtomicXor`, relaxed load/store, `DMB` |
| `ssa/_gen/generic.rules` | Constant folding (identity → Load), CondSelect → math transforms |
| `ssa/_gen/AMD64.rules` | Relaxed/release store → `MOV`, CAX lowering, `MFENCE` coalescing |
| `ssa/_gen/ARM64.rules` | CAX/Xor lowering, relaxed load/store → `MOV`, `DMB` coalescing |
| `amd64/ssa.go` | Code generation: `MFENCE`, CAX (`CMPXCHG`), Xor (CAS loop) |
| `arm64/ssa.go` | Code generation: relaxed load/store, branchless LSE RMW variants, CAX LL/SC, and barriers |

---

## Implementation Architecture

### Design Principle: SSA Op Reuse + Targeted Extensions

The atomix intrinsics reuse Go's existing SSA ops where possible (Load, Store, Add, Swap, CAS, And, Or) and add new ops only for operations that Go's standard library does not provide:

- **CAX** (CompareAndExchange returning old value): `AtomicCompareAndExchange32`/`64` + Variant
- **Xor** (atomic XOR returning old value): `AtomicXor32value`/`64value` + Variant
- **Relaxed load/store** (no ordering): `AtomicLoad8Relaxed`/`32Relaxed`/`64Relaxed`/`PtrRelaxed`, `AtomicStore8Relaxed`/`32Relaxed`/`64Relaxed`/`PtrRelaxedNoWB`
- **Barriers**: `AMD64.MFENCE`, `ARM64.DMB`

The ordering distinction manifests differently per architecture:
- **AMD64 (TSO):** All orderings map to the same SSA op (hardware provides implicit ordering)
- **ARM64 Load/Store:** Different SSA ops exist for Relaxed vs Acquire/Release (e.g., `OpAtomicLoad64Relaxed` vs `OpAtomicLoad64`)
- **ARM64 RMW:** All orderings map to the same `Variant` SSA op, which lowers to the AcqRel instruction (see [Known Limitation](#known-limitation-arm64-rmw-over-ordering))

### SSA Op Mapping

**RMW operations** (Swap, CAS, Add, And, Or, Xor):

| Operation | Generic SSA Op | ARM64 Variant SSA Op |
|-----------|---------------|---------------------|
| Swap32 | `OpAtomicExchange32` | `OpAtomicExchange32Variant` |
| Swap64 | `OpAtomicExchange64` | `OpAtomicExchange64Variant` |
| CAS32 | `OpAtomicCompareAndSwap32` | `OpAtomicCompareAndSwap32Variant` |
| CAS64 | `OpAtomicCompareAndSwap64` | `OpAtomicCompareAndSwap64Variant` |
| CAX32 | `OpAtomicCompareAndExchange32` | (direct, no Variant) |
| CAX64 | `OpAtomicCompareAndExchange64` | (direct, no Variant) |
| Add32 | `OpAtomicAdd32` | `OpAtomicAdd32Variant` |
| Add64 | `OpAtomicAdd64` | `OpAtomicAdd64Variant` |
| And32 | `OpAtomicAnd32value` | `OpAtomicAnd32valueVariant` |
| And64 | `OpAtomicAnd64value` | `OpAtomicAnd64valueVariant` |
| Or32 | `OpAtomicOr32value` | `OpAtomicOr32valueVariant` |
| Or64 | `OpAtomicOr64value` | `OpAtomicOr64valueVariant` |
| Xor32 | `OpAtomicXor32value` | `OpAtomicXor32valueVariant` |
| Xor64 | `OpAtomicXor64value` | `OpAtomicXor64valueVariant` |

**Load operations** (ordering-differentiated SSA ops):

| Ordering | 32-bit | 64-bit | Pointer |
|----------|--------|--------|---------|
| Relaxed | `OpAtomicLoad32Relaxed` | `OpAtomicLoad64Relaxed` | `OpAtomicLoadPtrRelaxed` |
| Acquire | `OpAtomicLoad32` | `OpAtomicLoad64` | `OpAtomicLoadPtr` |

**Store operations** (ordering-differentiated SSA ops):

| Ordering | 32-bit | 64-bit | Pointer |
|----------|--------|--------|---------|
| Relaxed | `OpAtomicStore32Relaxed` | `OpAtomicStore64Relaxed` | `OpAtomicStorePtrRelaxedNoWB` |
| Release | `OpAtomicStoreRel32` | `OpAtomicStoreRel64` | `OpAtomicStorePtrNoWB` |

**Barrier operations** (architecture-specific SSA ops):

| Ordering | AMD64 | ARM64 |
|----------|-------|-------|
| Acquire | no-op | `OpARM64DMB` (0x9 = ISHLD) |
| Release | no-op | `OpARM64DMB` (0xA = ISHST) |
| AcqRel | `OpAMD64MFENCE` | `OpARM64DMB` (0xB = ISH) |

### Intrinsic Registration Patterns

All intrinsics are registered in `ssagen/intrinsics.go` using `addF` with architecture filtering.

**AMD64 pattern** — direct helper functions emitting ordering-agnostic SSA ops:

```go
// All orderings share the same helper (TSO makes them identical)
atomixAdd64 := func(s *state, n *ir.CallExpr, args []*ssa.Value) *ssa.Value {
    v := s.newValue3(ssa.OpAtomicAdd64,
        types.NewTuple(types.Types[types.TUINT64], types.TypeMem),
        args[0], args[1], s.mem())
    s.vars[memVar] = s.newValue1(ssa.OpSelect1, types.TypeMem, v)
    return s.newValue1(ssa.OpSelect0, types.Types[types.TINT64], v)
}

addF("code.hybscloud.com/atomix/internal/arch", "AddInt64Relaxed", atomixAdd64, sys.AMD64)
addF("code.hybscloud.com/atomix/internal/arch", "AddInt64Acquire", atomixAdd64, sys.AMD64)
addF("code.hybscloud.com/atomix/internal/arch", "AddInt64Release", atomixAdd64, sys.AMD64)
addF("code.hybscloud.com/atomix/internal/arch", "AddInt64AcqRel",  atomixAdd64, sys.AMD64)
```

**ARM64 RMW pattern** — `makeAtomicGuardedIntrinsicARM64` with LSE Variant ops:

```go
// All orderings share the same Variant SSA op (over-ordered to AcqRel)
addF("code.hybscloud.com/atomix/internal/arch", "AddInt64Relaxed",
    makeAtomicGuardedIntrinsicARM64(ssa.OpAtomicAdd64, ssa.OpAtomicAdd64Variant,
        types.TINT64, atomicEmitterARM64), sys.ARM64)
addF("code.hybscloud.com/atomix/internal/arch", "AddInt64Acquire",
    makeAtomicGuardedIntrinsicARM64(ssa.OpAtomicAdd64, ssa.OpAtomicAdd64Variant,
        types.TINT64, atomicEmitterARM64), sys.ARM64)
addF("code.hybscloud.com/atomix/internal/arch", "AddInt64Release",
    makeAtomicGuardedIntrinsicARM64(ssa.OpAtomicAdd64, ssa.OpAtomicAdd64Variant,
        types.TINT64, atomicEmitterARM64), sys.ARM64)
addF("code.hybscloud.com/atomix/internal/arch", "AddInt64AcqRel",
    makeAtomicGuardedIntrinsicARM64(ssa.OpAtomicAdd64, ssa.OpAtomicAdd64Variant,
        types.TINT64, atomicEmitterARM64), sys.ARM64)
```

**CAX pattern** — direct on both architectures with no LSE-guarded wrapper:

```go
atomixCax64 := func(s *state, n *ir.CallExpr, args []*ssa.Value) *ssa.Value {
    v := s.newValue4(ssa.OpAtomicCompareAndExchange64,
        types.NewTuple(types.Types[types.TUINT64], types.TypeMem),
        args[0], args[1], args[2], s.mem())
    s.vars[memVar] = s.newValue1(ssa.OpSelect1, types.TypeMem, v)
    return s.newValue1(ssa.OpSelect0, types.Types[types.TINT64], v)
}

// Registered on both archs in a single call
addF("code.hybscloud.com/atomix/internal/arch", "CaxInt64Relaxed", atomixCax64, sys.AMD64, sys.ARM64)
```

**Load/Store pattern** — ordering-specific SSA ops, registered on both architectures:

```go
// Relaxed load (plain MOV on ARM64, no acquire semantics)
atomixLoad64Relaxed := func(s *state, n *ir.CallExpr, args []*ssa.Value) *ssa.Value {
    v := s.newValue2(ssa.OpAtomicLoad64Relaxed, ...)
    // ...
}

// Acquire load (LDAR on ARM64)
atomixLoad64Acquire := func(s *state, n *ir.CallExpr, args []*ssa.Value) *ssa.Value {
    v := s.newValue2(ssa.OpAtomicLoad64, ...)
    // ...
}

addF("...arch", "LoadInt64Relaxed", atomixLoad64Relaxed, sys.AMD64, sys.ARM64)
addF("...arch", "LoadInt64Acquire", atomixLoad64Acquire, sys.AMD64, sys.ARM64)
```

**Critical:** Use `addF` (not `add`) when specifying an architecture list.

### Known Limitation: ARM64 RMW Over-Ordering

For `Swap`, `CAS`, `Add`, `And`, `Or` and `Xor`, every requested ordering selects the same `Variant` SSA operation for that update. For example, `AddInt64Relaxed` uses `LDADDAL` and `SwapInt32Release` uses `SWPAL`. These instructions provide acquire-release ordering. Load and store selection still depends on the requested order.

### 128-bit CAS Intrinsics

Pair comparisons use assembly on the four primary architectures. On amd64 they use `LOCK CMPXCHG16B`. The default arm64 path uses LSE `CASP` and the `atomix_llsc` build uses exclusive pairs. The [platform requirements](README.md#128-bit-operations) cover alignment, memory attributes and targets that need external synchronization.

### Build and Verify

Select the [Atomix toolchain](README.md#compiler-intrinsics) and run this check from the module root. It isolates the three `Uint64` methods so unrelated instructions cannot satisfy the check.

```bash
go version
go tool compile -V=full
GOOS=linux GOARCH=arm64 go build -gcflags='-S' . 2>&1 | awk '
/^code.hybscloud.com.* STEXT/ {show = $1 ~ /Uint64\)\.(LoadAcquire|StoreRelease|AddRelaxed)$/}
show && /STEXT|LDADDAL|\tLDAR|\tSTLR/'
```

Look for `LDAR` in `LoadAcquire`, `STLR` in `StoreRelease` and `LDADDALD` in `AddRelaxed`. The last mnemonic is the Go assembler spelling for a 64-bit `LDADDAL`. To check an application, inspect the caller too. Inlining and [constant folding](#constant-folding) can change which instructions remain.

## Troubleshooting

| Observation | What to check |
|---|---|
| An expected instruction is missing | Check `go version`, `go tool compile -V=full` and `go env GOROOT` against the selected compiler release. |
| A call to `internal/arch` remains | Identify the function and target. Pair operations and assembly-only backends retain calls. Intrinsics require a recognized direct call. |
| A compiler registration has no effect | Match the exact `internal/arch` function name, package path and target architecture. Callers should keep importing `code.hybscloud.com/atomix`. |
| A relaxed arm64 update uses an `AL` instruction | Check the [RMW mapping](#known-limitation-arm64-rmw-over-ordering). This is expected for the LSE variants above. |

---

## Compiler Optimizations

The following optimizations apply to the Atomix compiler.

### Constant Folding

Identity operations are optimized to simpler loads at compile time via rules in `generic.rules`:

| Pattern | Optimization | Rationale |
|---------|--------------|-----------|
| `Add(ptr, 0)` | `Load(ptr)` | Adding zero returns current value |
| `Or(ptr, 0)` | `Load(ptr)` | OR with zero is identity |
| `And(ptr, ^0)` | `Load(ptr)` | AND with all-ones is identity |
| `Xor(ptr, 0)` | `Load(ptr)` | XOR with zero is identity |

Both base and Variant SSA ops are folded (e.g., `AtomicAdd64` and `AtomicAdd64Variant` both fold). Applied in the SSA generic rewrite pass before architecture-specific lowering.

The load preserves the numeric result but can lose the release effect of the update. Avoid relying on these constant operations for publication with affected compilers. Use an explicit load when only a read is needed.

### Relaxed Memory Ordering Optimization

On ARM64, relaxed scalar loads and stores use plain memory instructions.

| Operation | Relaxed | Acquire/Release |
|-----------|---------|-----------------|
| Load | `LDR` (plain load) | `LDAR` (load-acquire) |
| Store | `STR` (plain store) | `STLR` (store-release) |

The cost of `LDAR` and `STLR` depends on the processor.

On x86-64 (TSO), both relaxed and release stores use plain `MOV`:

| Operation | Relaxed | Release |
|-----------|---------|---------|
| Store | `MOV` | `MOV` |

**Rationale:** x86-64 TSO guarantees that all stores have implicit release semantics. A plain `MOV` instruction provides store-release ordering without requiring `XCHG` or `LOCK` prefix. This optimization was implemented via dedicated `AtomicStoreRel32`/`AtomicStoreRel64` SSA operations that lower directly to `MOVLstore`/`MOVQstore`.

### Fence Coalescing

Adjacent memory barriers are merged via rules in `ARM64.rules` and `AMD64.rules`:

**ARM64 DMB coalescing:**
```
DMB x; DMB x → DMB x             (duplicate elimination, any kind)
DMB ISH; DMB ISHLD → DMB ISH     (full barrier subsumes acquire)
DMB ISH; DMB ISHST → DMB ISH     (full barrier subsumes release)
DMB ISHLD; DMB ISH → DMB ISH     (commutative)
DMB ISHST; DMB ISH → DMB ISH     (commutative)
DMB ISHLD; DMB ISHST → DMB ISH   (acquire + release = full)
DMB ISHST; DMB ISHLD → DMB ISH   (commutative)
```

DMB constants: `0x9` = ISHLD (acquire), `0xA` = ISHST (release), `0xB` = ISH (full).

**x86-64 MFENCE coalescing:**
```
MFENCE; MFENCE → MFENCE          (duplicate elimination)
```

### LSE Instruction Selection (ARM64)

The Atomix compiler selects the LSE variant directly for the six operations [listed above](#known-limitation-arm64-rmw-over-ordering). This path has no runtime LSE check. `CompareExchange` uses the separate `CAX` lowering with exclusive loads and stores. Building with `-tags=atomix_llsc` changes the 128-bit routines only. The scalar LSE requirement still applies.

## Performance Tips

Choose the ordering the caller needs. For a byte count that readers only need after a batch, sum locally and issue one shared update.

```go
var total atomix.Uint64
var batch uint64
for _, size := range []uint64{64, 128} {
	batch += size
}
fmt.Println(total.AddRelaxed(batch))
```

This prints `192`. Readers lose the intermediate count of `64`. If each increment matters, [add each size separately](README.md#count-bytes). If readers also need the bytes, [publish the completed payload](README.md#publish-a-message) before they access it.

Use `CompareExchange` when the update depends on a condition, such as [reserving a slot only while one is available](README.md#retry-a-reservation). For an unconditional increment, `Add` expresses the update directly and avoids a caller-side retry loop.

---

## Intrinsic Count Summary

| Category | Functions | Breakdown | addF Calls | Registration Pattern |
|----------|-----------|-----------|------------|---------------------|
| Load | 12 | 6 types × 2 orderings | 12 | Both archs per call |
| Store | 12 | 6 types × 2 orderings | 12 | Both archs per call |
| Add | 20 | 5 types × 4 orderings | 40 | Separate AMD64/ARM64 |
| Swap | 24 | 6 types × 4 orderings | 48 | Separate AMD64/ARM64 |
| CAS | 24 | 6 types × 4 orderings | 48 | Separate AMD64/ARM64 |
| CAX | 24 | 6 types × 4 orderings | 24 | Both archs per call |
| And | 20 | 5 types × 4 orderings | 40 | Separate AMD64/ARM64 |
| Or | 20 | 5 types × 4 orderings | 40 | Separate AMD64/ARM64 |
| Xor | 20 | 5 types × 4 orderings | 40 | Separate AMD64/ARM64 |
| Barriers | 3 | 3 orderings | 6 | Separate AMD64/ARM64 |
| **Total** | **179** | | **310** | |

**Notes:**
- "Functions" = unique `internal/arch` functions intrinsified (on both AMD64 and ARM64).
- "addF Calls" = total registrations in `intrinsics.go`. "Separate AMD64/ARM64" means each function is registered twice (one `addF` per arch). "Both archs per call" means a single `addF` specifies `sys.AMD64, sys.ARM64`.
- Types: Int32, Uint32, Int64, Uint64, Uintptr (5 types). Swap/CAS/CAX add Pointer (6 types).
- Sub/Inc/Dec are Go-level wrappers over Add; they are not separate intrinsics.
- AMD64 uses direct helper functions for all operations. ARM64 uses `makeAtomicGuardedIntrinsicARM64` for RMW operations (Swap, CAS, Add, And, Or, Xor) and direct helpers for Load, Store, CAX, and Barriers.

---

## References

- [Go SSA documentation](https://github.com/golang/go/tree/master/src/cmd/compile/internal/ssa)
- [Atomix compiler releases](https://github.com/hayabusa-cloud/go/releases)
- [ARM Architecture Reference Manual](https://developer.arm.com/documentation/ddi0487/latest)
- [Intel 64 and IA-32 SDM](https://www.intel.com/content/www/us/en/developer/articles/technical/intel-sdm.html)
- [RISC-V ISA Specification](https://riscv.org/technical/specifications/)
- [LoongArch Reference Manual](https://loongson.github.io/LoongArch-Documentation/)
