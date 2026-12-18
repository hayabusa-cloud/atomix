# atomix

Use `atomix` to choose memory ordering per operation. Start with [what the reader may use](agents/publication.md). Build and test with the [Atomix Go compiler](README.md#compiler-intrinsics), Go 1.27 or later.

- Count independent events with `AddRelaxed`. To publish a payload, write it before `StoreRelease` and read it only after `LoadAcquire` observes that store. For integers and booleans, plain `Load` and `Store` default to relaxed ordering.
- Keep Go references in `Pointer[T]`. Align atomic values and never copy them after first use. Check [128-bit support](README.md#128-bit-operations) before sharing a pair.
- Choose `CompareAndSwap` for a success flag or `CompareExchange` to reuse the observed value on a retry. Check [which value an update returns](README.md#operations).

From the module root, run `go test -timeout=120s -run '^Example' -v .` with the selected compiler. In your caller, check both an early read and a read after publication.
