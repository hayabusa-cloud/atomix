# atomix

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/atomix.svg)](https://pkg.go.dev/code.hybscloud.com/atomix)
[![Go Report Card](https://goreportcard.com/badge/github.com/hayabusa-cloud/atomix)](https://goreportcard.com/report/github.com/hayabusa-cloud/atomix)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/atomix/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/atomix)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

**语言:** [English](README.md) | 简体中文 | [日本語](README.ja.md) | [Español](README.es.md) | [Français](README.fr.md)

Go 语言的显式内存序原子操作库。

## 概述

Go 的 `sync/atomic` 提供顺序一致性的原子操作。本库通过架构特定实现，暴露 C++11/C11 内存模型的内存序（Relaxed、Acquire、Release、AcqRel）。

```go
import "code.hybscloud.com/atomix"

var counter atomix.Int64

// 带内存序后缀的方法 API
counter.AddRelaxed(1)    // Relaxed：无同步
counter.Add(1)           // AcqRel：默认 RMW 内存序

// 用于原始内存的指针 API
var flags int32
atomix.Relaxed.StoreInt32(&flags, 1)
val := atomix.Acquire.LoadInt32(&flags)
```

## 安装

```bash
go get code.hybscloud.com/atomix
```

**要求:** Go 1.27+

## 内存序

本库实现了 C++11 内存模型的四种内存序：

| 内存序 | 语义 |
|--------|------|
| **Relaxed** | 仅保证原子性，无同步或顺序约束 |
| **Acquire** | 后续读写不能重排到此加载之前，与 Release 存储配对 |
| **Release** | 向使用 Acquire 的读取方发布先前的写入。除默认 arm64 实现的 128 位存储外，也保证先前读取的顺序。 |
| **AcqRel** | 结合 Acquire 和 Release 语义，用于读-修改-写操作 |

### 内存序选择

无内存序后缀的方法至少保证以下内存序。
- 加载操作：Relaxed
- 存储操作：Relaxed
- 读-修改-写操作：AcqRel

使用 `StoreRelease` 和 `LoadAcquire` 在 goroutine 之间发布数据。在 arm64 上，`Uint64.LoadRelaxed` 使用 `LDR`，`Uint64.LoadAcquire` 使用 `LDAR`。

### 内存序选择矩阵

| 使用场景 | 内存序 | 原因 |
|----------|--------|------|
| 统计计数器 | Relaxed | 无需同步，可接受最终一致性 |
| 引用计数 | AcqRel | 确保释放前对象状态可见 |
| 生产者-消费者标志 | Release/Acquire | 生产者释放数据，消费者获取 |
| 自旋锁获取 | Acquire | 临界区读取必须看到之前的写入 |
| 自旋锁释放 | Release | 临界区写入必须在解锁前完成 |
| 序列锁 | AcqRel | 双向都需要顺序保证 |

## 类型

### 值类型

| 类型 | 大小 | 描述 |
|------|------|------|
| `Bool` | 4 字节 | 原子布尔值（底层为 uint32） |
| `Int32`, `Uint32` | 4 字节 | 32 位整数 |
| `Int64`, `Uint64` | 8 字节 | 64 位整数 |
| `Uintptr` | 8 字节 | 指针大小的整数 |
| `Pointer[T]` | 8 字节 | 泛型原子指针 |
| `Int128`, `Uint128` | 16 字节 | 128 位整数（需要 16 字节对齐） |

Go 引用请使用 `Pointer[T]`。它能让目标对象保持可达，即使方法带有 `Relaxed` 后缀，也保证顺序一致性。

### 填充类型

填充变体（`Int64Padded`、`Uint64Padded` 等）占用完整的缓存行（64 字节），防止多个 CPU 核心访问多个原子变量时的伪共享。

```go
// 无填充：变量可能共享缓存行，导致争用
var a, b atomix.Int64  // 可能在内存中相邻

// 有填充：每个变量占用独立的缓存行
var a, b atomix.Int64Padded  // 保证 64 字节间隔
```

## 操作

| 操作 | 返回值 | 描述 |
|------|--------|------|
| `Load` | 值 | 原子读取 |
| `Store` | — | 原子写入 |
| `Swap` | 旧值 | 原子交换 |
| `CompareAndSwap` | bool | 交换成功返回 true |
| `CompareExchange` | 旧值 | 无论成功与否都返回原值 |
| `Add`, `Sub` | 新值 | 原子算术运算 |
| `Inc`, `Dec` | 新值 | 原子加减 1 |
| `And`, `Or`, `Xor` | 旧值 | 原子位运算 |
| `Max`, `Min` | 旧值 | 原子最大/最小值 |

**返回值语义:** 包装类型 Add/Sub/Inc/Dec 以及指针式 32/64/uintptr Add/Sub 返回**新值**。指针式 `MemoryOrder.AddInt128` 和 `MemoryOrder.AddUint128` 返回**旧值**。Swap/And/Or/Xor/Max/Min 返回**旧值**。

### CompareAndSwap 与 CompareExchange

```go
// CompareAndSwap：返回成功/失败
if v.CompareAndSwap(old, new) {
    // 成功
}

// CompareExchange：返回原值（可实现无需单独 Load 的 CAS 循环）
for {
    old := v.Load()
    new := transform(old)
    if v.CompareExchange(old, new) == old {
        break  // 成功
    }
}
```

## 指针 API

用于内存映射区域、共享内存或 io_uring 环的交互：

```go
var flags int32

atomix.Relaxed.StoreInt32(&flags, 1)
val := atomix.Acquire.LoadInt32(&flags)
atomix.Release.CompareAndSwapInt32(&flags, 0, 1)
```

指针 API 操作原始的 `*int32`、`*int64` 等，而非包装类型。当原子变量无法使用包装类型时（如内核共享结构中的字段）很有用。

`MemoryOrder` 操作 `*unsafe.Pointer` 时可能跳过 GC 写屏障。在槽中存有该指针期间，以及所有读取方用完该指针之前，调用方必须通过独立于槽的方式让目标对象存活并保持地址稳定。所有更新（包括清空槽）都必须能在没有写屏障的情况下安全完成。

## 128 位操作

128 位原子操作需要 16 字节对齐。对于共享内存使用放置辅助函数：

```go
buf := make([]byte, 32)
_, ptr := atomix.PlaceAlignedUint128(buf, 0)
ptr.Store(lo, hi)

var v atomix.Uint128  // 需确保该变量放置在 16 字节对齐地址
v.Store(lo, hi)
```

| 架构 | 128 位实现 |
|------|-----------|
| amd64 | `LOCK CMPXCHG16B` |
| arm64 | `LDP`/`STP` 和 `CASP` |
| riscv64, loong64 | riscv64 使用低 64 位 LR/SC，loong64 使用 LL/SC 模拟；不是真正的 128 位原子性 |

在 riscv64 和 loong64 上，128 位值的 `SwapAcquire`、`SwapRelease` 和 `SwapAcqRel` 会别名到低 64 位的 relaxed swap 路径；需要 acquire/release 发布语义时，请使用单独的 32/64 位同步原语或外部同步。

**注意:** 128 位原子操作主要用于双字 CAS 模式（如带版本计数器的无锁数据结构）。

## 架构实现

### x86-64 (TSO)

x86-64 提供全存储序（TSO），这是一种强内存模型：
- 所有加载都有隐式 acquire 语义
- 所有存储都有隐式 release 语义
- 存储-加载序需要显式屏障（MFENCE）或锁定指令

因此，在 x86-64 上所有内存序变体编译为相同的机器码。显式内存序在 x86-64 上的主要作用是文档化和可移植性。

| 操作 | 指令 | 备注 |
|------|------|------|
| Load | `MOV` | 普通内存访问 |
| Store | `MOV` | 普通内存访问 |
| Add | `LOCK XADD` | 指令返回旧操作数；承诺返回新值的 Add API 会在指令后计算新值 |
| Swap | `XCHG` | 隐式 LOCK |
| CAS | `LOCK CMPXCHG` | |
| And/Or/Xor | `LOCK CMPXCHG` 循环 | 通过 CAS 循环返回旧值 |
| CAS128 | `LOCK CMPXCHG16B` | |

Load 和 Store 用纯 Go 实现以便编译器内联。

### ARM64（弱序）

arm64 的 32/64 位原子操作使用 LSE 指令，后缀表示内存序。

**后缀含义：** 无后缀 = Relaxed，`A` = Acquire，`L` = Release，`AL` = Acquire-Release

| 操作 | Relaxed | Acquire | Release | AcqRel |
|------|---------|---------|---------|--------|
| Load | `LDR` | `LDAR` | — | — |
| Store | `STR` | — | `STLR` | — |
| Add | `LDADD` | `LDADDA` | `LDADDL` | `LDADDAL` |
| CAS | `CAS` | `CASA` | `CASL` | `CASAL` |
| Swap | `SWP` | `SWPA` | `SWPL` | `SWPAL` |
| And | `LDCLR`† | `LDCLRA` | `LDCLRL` | `LDCLRAL` |
| Or | `LDSET` | `LDSETA` | `LDSETL` | `LDSETAL` |
| Xor | `LDEOR` | `LDEORA` | `LDEORL` | `LDEORAL` |

† `LDCLR` 清除位（与补码进行 AND）。实现 `And(mask)` 需要传入 `~mask`。

Relaxed 加载/存储用纯 Go 实现以便内联。其他内存序使用 LSE 指令的汇编实现。

#### 128 位操作

| 构建标签 | 指令 | 目标硬件 |
|----------|------|----------|
| （默认） | `LDP`/`STP`、`CASP` | 支持 LSE2 的 ARMv8.4+ |
| `-tags=atomix_llsc` | `LDXP`/`STXP` | 支持 LSE 的较早期 arm64 CPU |

默认实现中，对齐的成对加载和存储要求使用内外缓存属性均为 Write-Back 的 Normal 内存，例如 Go 堆。128 位 release 存储使用 `DMB ISHST` 发布先前的写入。若先前的读取必须排在该存储之前，应对该读取使用 acquire 加载。LL/SC 实现即使在加载或 compare-exchange 失败时也需要可写内存。

### RISC-V 64 位

RISC-V RVWMO（弱内存序）使用显式栅栏指令：

| 操作 | 实现 |
|------|------|
| Load Relaxed | `LD` |
| Load Acquire | `LD` + `FENCE R,RW` |
| Store Relaxed | `SD` |
| Store Release | `FENCE RW,W` + `SD` |
| RMW | `AMO` 指令配合 `.aq`/`.rl` 修饰符 |

128 位操作使用低 64 位 LR/SC 模拟，可能出现撕裂读取。

### LoongArch 64 位

LoongArch 使用 DBAR（数据屏障）指令：

| 操作 | 实现 |
|------|------|
| Load Relaxed | `LD.D` |
| Load Acquire | `LD.D` + `DBAR` |
| Store Relaxed | `ST.D` |
| Store Release | `DBAR` + `ST.D` |
| RMW | `AM*_DB` 指令 |

128 位操作使用低 64 位 LL/SC 模拟，可能出现撕裂读取。

### 回退

不支持的架构使用 `sync/atomic`，提供顺序一致性。回退架构上的 128 位操作**非原子**（两个独立的 64 位操作）。

## 设计原理

### 显式内存序

1. **弱序架构上的指令选择**: ARM64/RISC-V 根据内存序需求选择不同的指令
2. **文档化**: 内存序后缀记录同步意图
3. **可移植性**: 代码显式指定需求，而非依赖架构特定保证
4. **正确性**: 使内存序决策显式且可审查

### 与 sync/atomic 的比较

sync/atomic 为所有操作提供一个顺序一致性内存序：
- 所有操作使用单一内存序合约
- 在 Go 支持架构上行为可移植
- 不需要逐操作选择内存序

atomix 面向：
- 无锁数据结构
- 内核或硬件接口互操作（io_uring、共享内存）
- 已带显式内存序的 C/C++ 代码移植
- 通过显式内存序控制指令选择的 ARM64/RISC-V 路径

## 平台支持

| 平台 | 实现 |
|------|------|
| linux/amd64 | 原生汇编 |
| linux/arm64 | 默认面向支持 LSE2 的 ARMv8.4+ |
| linux/riscv64 | 原生汇编（128 位模拟） |
| linux/loong64 | 原生汇编（128 位模拟） |
| darwin/amd64, darwin/arm64 | 原生汇编 |
| freebsd/amd64, freebsd/arm64 | 原生汇编 |
| 其他 | sync/atomic 回退 |

## 编译器内联

atomix 提供定制的 Go 编译器，直接生成内联原子指令代替函数调用。这将函数调用转换为单条 CPU 指令，消除调用开销。

### 编译器工作流

```bash
# 安装最新版 Atomix 编译器，也可导出 COMPILER_TAG 以选择特定版本
make install-compiler

# 使用内联编译器构建
make build

# 使用内联编译器测试（测试超时 120s）
make test

# 使用更长超时运行基准测试
make bench

# 验证内联是否生效
make verify
```

### 编译器功能

定制编译器为 atomix 添加 SSA 操作：

| 操作 | x86-64 | ARM64 |
|------|--------|-------|
| Load (Relaxed) | `MOV` | `LDR` |
| Load (Acquire) | `MOV` | `LDAR` |
| Store (Relaxed) | `MOV` | `STR` |
| Store (Release) | `MOV` | `STLR` |
| Add (AcqRel) | `LOCK XADD` | `LDADDAL` |
| CAS | `LOCK CMPXCHG` | `CASAL` |

**x86-64 TSO 优化：** Release 存储使用普通 `MOV` 而非 `XCHG`，利用 x86-64 的全存储顺序（TSO）为所有存储提供隐式 release 语义。

### 手动编译器安装

手动构建时，将 `COMPILER_TAG` 设为基于 Go 1.27 或更高版本的 Atomix 编译器发布标签。[编译器发布列表](https://github.com/hayabusa-cloud/go/releases)

```bash
# 克隆内联编译器
sdk="$HOME/sdk/$COMPILER_TAG"
git clone --branch "$COMPILER_TAG" --depth 1 https://github.com/hayabusa-cloud/go.git "$sdk"

# 构建编译器
(cd "$sdk/src" && ./make.bash)

# 用于 atomix
GOTOOLCHAIN=local GOROOT="$sdk" "$sdk/bin/go" build ./...
```

详细实现文档见 [intrinsics.md](./intrinsics.md)。

## 许可证

MIT — 见 [LICENSE](./LICENSE)。

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com/)
