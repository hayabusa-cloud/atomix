# atomix

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/atomix.svg)](https://pkg.go.dev/code.hybscloud.com/atomix)
[![CI](https://github.com/hayabusa-cloud/atomix/actions/workflows/ci.yml/badge.svg)](https://github.com/hayabusa-cloud/atomix/actions/workflows/ci.yml)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/atomix/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/atomix)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Go のアトミック操作ごとにメモリ順序を指定できます。

[English](./README.md) | [简体中文](./README.zh-CN.md) | [Español](./README.es.md) | **日本語** | [Français](./README.fr.md)

## 概要

`atomix` では、アトミック操作ごとにメモリ順序を選べます。どの順序が適切かは、読み手が更新を確認した時点でどのデータまで見える必要があるかによって決まります。

[バイト数を数える](#バイト数を数える)場合、合計だけが必要なら `AddRelaxed` で十分です。[メッセージを公開する](#メッセージを公開する)場合は、読み手が準備完了フラグを確認した時点で、メッセージの内容も読める必要があります。そこで、書き手は `StoreRelease` でフラグを立て、読み手は `LoadAcquire` で確認します。

## インストール

`atomix` とそれを使うプログラムのビルドには、Go 1.27 以降をベースとする [Atomix Go コンパイラ](https://github.com/hayabusa-cloud/go/releases) を使います。[ツールチェーンを設定](#コンパイラ組み込み関数)してから、プロジェクトに `atomix` を追加してください。

```bash
go get code.hybscloud.com/atomix
```

## 使い方

### バイト数を数える

`AddRelaxed` は呼び出すたびに加算後の合計を返します。64 バイト、続いて 128 バイトを加えると、順に `64`、`192` と表示されます。

```go
var bytes atomix.Uint64
fmt.Println(bytes.AddRelaxed(64))
fmt.Println(bytes.AddRelaxed(128))
```

### メッセージを公開する

書き手は `"ping"` を書き込んでから準備完了フラグを立てます。`StoreRelease` の前後で `tryRead` を呼び出し、いつからメッセージを読めるかを確認します。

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

最初の呼び出しでは、`tryRead` は `message` を読まずに `false` を返します。2 回目は `LoadAcquire` が `StoreRelease` の書き込んだ `true` を読み取るため、読み手は安全に `message` を参照でき、`ping true` と表示されます。

一度だけの受け渡しなら、このフラグだけで十分です。書き手が[同じ領域を再利用する](agents/publication.md)には、読み手が使い終えたことも確認する必要があります。

`atomix` モジュールのルートで [6 つのサンプル](example_test.go)をまとめて実行できます。

```bash
go test -timeout=120s -run '^Example' -v .
```

## メモリ順序

Go 標準の [`sync/atomic`](https://go.dev/ref/mem#atomic) はすべての操作で逐次一貫性を保証します。`atomix` では、先ほどの `LoadAcquire` や `StoreRelease` のように、メソッド名の接尾辞で操作ごとにメモリ順序を指定できます。

整数型とブール型では、`Load` と `Store` の既定値は `Relaxed`、`Add` や `Swap` などの読み出し・変更・書き込み操作の既定値は `AcqRel` です。

| 順序 | 保証 |
|---|---|
| `Relaxed` | 対応するビット幅のアクセスはアトミックです。他のメモリアクセスとの順序は保証しません。 |
| `Acquire` | 後続のアクセスがこの操作より前に移動するのを防ぎます。 |
| `Release` | 先行するアクセスがこの操作より後に移動するのを防ぎます。[arm64 のペアストアには制約](#128-ビット操作)があります。 |
| `AcqRel` | 読み出し・変更・書き込み操作の前後で両方の順序を保証します。 |

データの公開には `StoreRelease` を使います。値が変わらない更新は、ロードだけで終わることがあります。たとえば、`Max` と `Min` は更新が不要なら緩和順序のロードだけで値を返せます。また、コンパイラは `Add(0)` などを[定数畳み込み](intrinsics.md#constant-folding)でロードに置き換えることがあります。

## 操作

交換の成否だけが必要なら `CompareAndSwap` を使います。再試行する場合は、`CompareExchange` を使うと、失敗時に読み取った値をそのまま次の試行に使えます。

| 操作 | 戻り値 |
|---|---|
| `CompareAndSwap` | 交換が成功したかどうか |
| `CompareExchange` | 交換の成否にかかわらず、比較時に読み取った値 |
| `Swap`、`And`、`Or`、`Xor`、`Max`、`Min` | 更新前の値 |
| 各型の `Add` と `Sub`、128 ビット型の `Inc` と `Dec` | 更新後の値 |
| 32 ビット、64 ビット、`uintptr` のフィールドに対する `MemoryOrder` の加算 | 更新後の値 |
| `MemoryOrder.AddInt128` と `MemoryOrder.AddUint128` | 更新前のペア |

### スロットの確保を再試行する

最初に空きスロット数を読み取ると、空きは 2 つあります。ここでは `CompareAndSwap` を使って、ループに入る前に別の呼び出し元が 1 つ確保する状況を再現します。交換は成功し、`true` と表示されます。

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

最初の `CompareExchange` は `2` を期待していますが、読み取った値は `1` です。ループは `retry 1` と表示し、空き数を読み直さずにこの値で再試行します。最後のスロットを確保すると `remaining 0` と表示されます。空き数がゼロなら、減算せずにループを抜けます。

## 型

個々のフィールドには `Bool`、`Int32`、`Uint32`、`Int64`、`Uint64`、`Uintptr` を使います。アラインメントを満たしていればゼロ値から使えます。32 ビット環境でも、32 ビット語は 4 バイト境界、64 ビット語は 8 バイト境界に配置してください。一度使ったアトミック値はコピーしないでください。

別々のコアが隣り合うカウンターを更新する場合、パディングで偽共有を抑えられます。`Uint64Padded` の配列ではカウンターの間隔が `CacheLineSize` バイト（64 バイト）になります。先頭アドレスもその境界に合わせるには `PlaceCacheAlignedUint64` を使います。

### Go の参照

複数の goroutine で設定を共有するには、不変のスナップショットを指すポインターを公開します。`Pointer[T]` は内部で `sync/atomic.Pointer[T]` を使い、参照先を到達可能な状態に保ちます。`Relaxed` 付きのメソッドを含め、すべてのメソッドが逐次一貫性を保証します。

```go
type Config struct{ Limit int }
var current atomix.Pointer[Config]
current.Store(&Config{Limit: 8})
snapshot := current.Load()

current.Store(&Config{Limit: 16})
fmt.Println(snapshot.Limit, current.Load().Limit)
```

設定を差し替えても、読み手が保持するスナップショットの上限は `8` のままです。新たにロードすると `16` が得られます。公開済みのオブジェクトを変更する場合は、フィールドへのアクセスを別途同期してください。

## ポインター API

共有リングバッファーの末尾インデックスがすでに `uint32` 型で定義されている場合は、`MemoryOrder` のメソッドでそのフィールドを直接操作できます。ここでは書き手が最初のスロットに値を書き込んでから、末尾インデックスを進めます。

```go
var slots [2]uint32
var tail uint32
slots[0] = 42
atomix.Release.StoreUint32(&tail, 1)

n := atomix.Acquire.LoadUint32(&tail)
fmt.Println(slots[:n])
```

読み手が取得した末尾インデックスは `1` なので、最初のスロットだけを読み、`[42]` と表示します。2 番目のスロットはまだ公開されていません。

`*unsafe.Pointer` の直接操作には注意が必要です。エスケープ解析や GC の書き込みバリアを迂回することがあります。ポインターをスロットから取り除き、すべての読み手が参照先を使い終えるまで、スロットとは別の手段で参照先の生存とアドレスの安定性を確保してください。スロットを空にする操作も含め、すべての更新をバリアなしで安全に行える必要があります。

## 128 ビット操作

`Uint128` と `Int128` は値を 2 つの 64 ビット語で受け渡し、引数も戻り値も下位語が先です。どちらも 16 バイト境界に配置した書き込み可能な領域を必要とします。Go では変数を単独で宣言してもこの境界は保証されないため、ここでは `PlaceAlignedUint128` を使います。31 バイトのバッファーがあれば、2 語と最大 15 バイトのパディングが収まります。

```go
buf := make([]byte, 31)
_, v := atomix.PlaceAlignedUint128(buf, 0)
v.Store(^uint64(0), 0)

fmt.Println(v.Add(1, 0))
fmt.Println(atomix.Relaxed.AddUint128(v, 1, 0))
fmt.Println(v.Load())
```

どちらの加算でも `0 1` と表示されますが、理由は異なります。`v.Add` は上位語に桁上がりした後の値を返し、`AddUint128` は 2 回目の加算の直前の値を返します。最後に `Load` を呼ぶと、結果が `1 1` になっていることを確認できます。

並行アクセス時に 2 語をまとめてアトミックに読み取れるかどうかは、対象のアーキテクチャによって決まります。

| ターゲット | 2 語への並行アクセス |
|---|---|
| amd64 | `CMPXCHG16B` でアトミック性を保証します。 |
| arm64 | 既定では `CASP` に LSE、境界をそろえた `LDP`/`STP` に LSE2 が必要です。Go のヒープのように、Inner と Outer がともに Write-Back の Normal メモリを使います。 |
| arm64 で `-tags=atomix_llsc` を指定 | LSE が必要です。ロード時や比較交換の失敗時にも、読み取ったペアを書き戻すことがあります。 |
| riscv64、loong64 | 下位語だけに LR/SC または LL/SC を使うため、異なる更新の値が混在することがあります。ペアの交換はすべて緩和順序です。呼び出し側でペア全体へのアクセスを同期してください。 |
| その他 | 代替実装ではスカラー値に `sync/atomic` を使い、ペアは 1 語ずつ読み書きします。呼び出し側でペア全体へのアクセスを同期してください。 |

arm64 の既定のビルドでは、128 ビットのリリースストアは `DMB ISHST` で先行する書き込みを公開します。読み出しをこのストアより前に順序付ける必要がある場合は、その読み出しにアクワイアロードを使います。

## コンパイラ組み込み関数

Linux または WSL2 では、インストーラーが Go 1.27 以降を使って最新の Atomix コンパイラをビルドします。`curl`、`tar`、`shasum` を用意し、リポジトリのルートで次のコマンドを実行してください。

```bash
make install-compiler
export GOROOT="$HOME/sdk/go-atomix"
export PATH="$GOROOT/bin:$PATH"
export GOTOOLCHAIN=local
go version
```

特定のバージョンを使うには、`make install-compiler` の実行前に `COMPILER_TAG` をエクスポートし、インストール後に `GOROOT` を `"$HOME/sdk/$COMPILER_TAG"` に設定します。

コンパイラの設定が済んだら、`make build` で `go vet` とパッケージのビルドを実行できます。`make test` は競合検出を有効にしてテストを実行し、`make verify` は生成されたアセンブリを表示します。ベンチマークには `make bench` を使います。

amd64 と arm64（Linux、macOS、FreeBSD）では、対応する 32 ビット幅、64 ビット幅、ポインター幅の操作をコンパイラがインライン展開します。Linux の riscv64 と loong64 ではアセンブリルーチンを使います。各メモリ順序の実装は[命令の対応表](intrinsics.md#instruction-mapping)を参照してください。

## ライセンス

[MIT](LICENSE)。

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
