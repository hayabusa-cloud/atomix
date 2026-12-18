# atomix

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/atomix.svg)](https://pkg.go.dev/code.hybscloud.com/atomix)
[![CI](https://github.com/hayabusa-cloud/atomix/actions/workflows/ci.yml/badge.svg)](https://github.com/hayabusa-cloud/atomix/actions/workflows/ci.yml)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/atomix/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/atomix)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

为 Go 的原子操作显式指定内存序。

[English](./README.md) | **简体中文** | [Español](./README.es.md) | [日本語](./README.ja.md) | [Français](./README.fr.md)

## 概述

使用 `atomix`，可以为每次原子操作指定内存序。选择哪种内存序，取决于读取方观察到更新时还需要看到哪些数据。

如果只关心[字节总数](#统计字节数)，用 `AddRelaxed` 累加即可。[发布消息](#发布消息)时，读取方看到就绪标志的同时，还必须能看到消息内容。为此，写入方用 `StoreRelease` 设置标志，读取方用 `LoadAcquire` 检查标志。

## 安装

构建 `atomix` 及使用它的程序需要基于 Go 1.27 或更高版本的 [Atomix Go 编译器](https://github.com/hayabusa-cloud/go/releases)。[配置好工具链](#编译器内建函数)后，在项目中添加依赖。

```bash
go get code.hybscloud.com/atomix
```

## 用法

### 统计字节数

统计流量时，`AddRelaxed` 每次都返回累加后的字节总数。先加 64 字节，再加 128 字节，两次调用依次返回 `64` 和 `192`。

```go
var bytes atomix.Uint64
fmt.Println(bytes.AddRelaxed(64))
fmt.Println(bytes.AddRelaxed(128))
```

### 发布消息

写入方先写入 `"ping"`，再设置就绪标志。下面在 `StoreRelease` 前后各调用一次 `tryRead`，观察读取方何时可以访问消息。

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

第一次调用时，`tryRead` 发现标志为 `false`，没有访问 `message`。第二次调用时，`LoadAcquire` 读到了 `StoreRelease` 写入的 `true`，读取方可以访问消息，程序输出 `ping true`。

只交接一次消息时，一个标志就够了。如果要[复用同一块存储](agents/publication.md)，写入方还须确认读取方已使用完毕。

在 `atomix` 模块根目录运行[全部六个示例](example_test.go)。

```bash
go test -timeout=120s -run '^Example' -v .
```

## 内存序

Go 标准库的 [`sync/atomic`](https://go.dev/ref/mem#atomic) 为所有操作提供顺序一致性保证。在 `atomix` 中，可以通过方法名的后缀为单次操作指定内存序，如上例中的 `LoadAcquire` 和 `StoreRelease`。

对于整数和布尔值，`Load` 和 `Store` 默认为 `Relaxed`，`Add` 和 `Swap` 等读改写操作默认为 `AcqRel`。

| 内存序 | 保证 |
|---|---|
| `Relaxed` | 在支持的位宽上保证原子性，不约束其他内存访问的顺序。 |
| `Acquire` | 后续访问不能移到本次操作之前。 |
| `Release` | 此前的访问不能移到本次操作之后，但 [arm64 上的双字存储有例外](#128-位操作)。 |
| `AcqRel` | 同时约束读改写操作前后的访问顺序。 |

发布数据时，请显式使用 `StoreRelease`。如果操作没有改变原值，实际执行的可能只有一次加载。例如，`Max` 和 `Min` 在无需更新时可以直接返回宽松加载的结果，编译器也可能将 `Add(0)` 等[常量更新折叠为加载](intrinsics.md#constant-folding)。

## 操作

选择比较交换方法时，关键在于调用方需要什么返回值。`CompareAndSwap` 返回交换是否成功。`CompareExchange` 返回比较时读到的值，如果与预期不符，可以直接用它重试。

| 操作 | 返回值 |
|---|---|
| `CompareAndSwap` | 交换是否成功 |
| `CompareExchange` | 比较时读到的值，无论交换是否成功 |
| `Swap`、`And`、`Or`、`Xor`、`Max`、`Min` | 旧值 |
| 封装类型的 `Add`、`Sub`，以及 128 位类型的 `Inc`、`Dec` | 新值 |
| `MemoryOrder` 对 32 位、64 位和 `uintptr` 字段的加法 | 新值 |
| `MemoryOrder.AddInt128` 和 `MemoryOrder.AddUint128` | 更新前的两个字 |

### 预留槽位时如何重试

假设调用方读到的空闲槽位数为 2。下面用 `CompareAndSwap` 模拟另一个调用方抢先预留了一个槽位。交换成功，程序输出 `true`。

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

第一次调用 `CompareExchange` 时，预期值为 `2`，实际读到的是 `1`。循环输出 `retry 1`，直接用这个值重试，省去了一次加载。成功预留最后一个槽位后，程序输出 `remaining 0`。如果读到的空闲槽位数为零，循环会在减法前退出。

## 类型

单个字段可以使用 `Bool`、`Int32`、`Uint32`、`Int64`、`Uint64` 或 `Uintptr`。只要存储地址对齐，就可以直接使用各类型的零值。32 位字须按 4 字节对齐，64 位字须按 8 字节对齐，即使在 32 位系统上也如此。原子值首次使用后不得复制。

当不同的 CPU 核心分别更新相邻的计数器时，填充有助于减少伪共享。`Uint64Padded` 数组中相邻计数器的间距为 `CacheLineSize` 字节（64 字节）。如果首个计数器也要按此边界对齐，请使用 `PlaceCacheAlignedUint64`。

### Go 引用

要在多个 goroutine 之间共享配置，可以发布指向不可变快照的指针。`Pointer[T]` 让目标对象保持可达，底层使用 `sync/atomic.Pointer[T]`。它的所有方法都提供顺序一致性保证，包括带有 `Relaxed` 后缀的方法。

```go
type Config struct{ Limit int }
var current atomix.Pointer[Config]
current.Store(&Config{Limit: 8})
snapshot := current.Load()

current.Store(&Config{Limit: 16})
fmt.Println(snapshot.Limit, current.Load().Limit)
```

替换配置后，读取方持有的快照不受影响，其中的上限仍为 `8`，重新加载则会读到 `16`。如果需要修改已发布对象的字段，请单独同步对这些字段的访问。

## 指针 API

共享环形缓冲区的尾索引可能已经定义为 `uint32`。用 `MemoryOrder` 的方法就能直接操作这个字段。下面的写入方先填好第一个槽位，再推进尾索引。

```go
var slots [2]uint32
var tail uint32
slots[0] = 42
atomix.Release.StoreUint32(&tail, 1)

n := atomix.Acquire.LoadUint32(&tail)
fmt.Println(slots[:n])
```

读取方读到尾索引 `1`，因此只访问第一个槽位，输出 `[42]`。此时第二个槽位尚未发布。

直接操作 `*unsafe.Pointer` 时还要考虑对象的生命周期。此类操作可能绕过逃逸分析和 GC 写屏障。请通过槽位以外的途径保持目标对象存活且地址稳定，直到指针已移出槽位、所有读取方也已用完该对象。每次更新，包括清空槽位，都必须能在没有写屏障的情况下安全执行。

## 128 位操作

`Uint128` 和 `Int128` 均以两个 64 位字传入和返回数值，低位字在前。两种类型都要求存储可写且按 16 字节对齐。单独声明 Go 变量无法保证这种对齐，因此示例使用 `PlaceAlignedUint128`。31 字节的缓冲区足以容纳两个字和最多 15 字节的填充。

```go
buf := make([]byte, 31)
_, v := atomix.PlaceAlignedUint128(buf, 0)
v.Store(^uint64(0), 0)

fmt.Println(v.Add(1, 0))
fmt.Println(atomix.Relaxed.AddUint128(v, 1, 0))
fmt.Println(v.Load())
```

两次加法都输出 `0 1`，原因各不相同。`v.Add` 向高位字进位后返回新值，`AddUint128` 则返回第二次加法之前的旧值。最后调用 `Load`，可以确认结果为 `1 1`。

并发访问时，能否将两个字作为一个整体原子地读取，取决于目标架构。

| 目标平台 | 并发访问两个字 |
|---|---|
| amd64 | 通过 `CMPXCHG16B` 保证原子性。 |
| arm64 | 默认实现的 `CASP` 需要 LSE，对齐的 `LDP`/`STP` 需要 LSE2。内存必须是内外层缓存属性均为写回的 Normal 内存，例如 Go 堆。 |
| arm64，使用 `-tags=atomix_llsc` | 需要 LSE。加载和失败的比较交换都可能将读到的两个字写回。 |
| riscv64、loong64 | 仅对低位字使用 LR/SC 或 LL/SC，两个字可能来自不同的更新。双字交换均走宽松路径，调用者须对整个双字做外部同步。 |
| 其他平台 | 回退实现对标量使用 `sync/atomic`，对双字则分别访问两个字。调用者须对整个双字做外部同步。 |

在 arm64 默认构建中，128 位释放存储使用 `DMB ISHST` 发布此前的写入。如果某次读取必须排在这次存储之前，请对该读取使用 `Acquire` 内存序。

## 编译器内建函数

在 Linux 或 WSL2 上，安装程序使用 Go 1.27 或更高版本构建最新版 Atomix 编译器。准备好 `curl`、`tar` 和 `shasum` 后，在仓库根目录运行以下命令。

```bash
make install-compiler
export GOROOT="$HOME/sdk/go-atomix"
export PATH="$GOROOT/bin:$PATH"
export GOTOOLCHAIN=local
go version
```

如需安装指定版本，请在运行 `make install-compiler` 前导出 `COMPILER_TAG`，然后将 `GOROOT` 设为 `"$HOME/sdk/$COMPILER_TAG"`。

安装后，`make build` 会运行 `go vet` 并构建包，`make test` 会启用竞态检测并运行测试，`make verify` 会显示生成的汇编代码。运行基准测试请用 `make bench`。

在 Linux、macOS 和 FreeBSD 的 amd64 和 arm64 平台上，编译器会内联支持的 32 位、64 位和指针宽度的操作。Linux 的 riscv64 和 loong64 使用汇编例程。各内存序的实现见[指令映射](intrinsics.md#instruction-mapping)。

## 许可证

[MIT](LICENSE)。

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
