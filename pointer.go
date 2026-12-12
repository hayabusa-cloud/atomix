// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package atomix

// Load atomically returns the stored pointer.
//
//go:nosplit
func (a *Pointer[T]) Load() *T {
	return a.v.Load()
}

// LoadRelaxed provides the same guarantees as [Pointer.Load].
//
//go:nosplit
func (a *Pointer[T]) LoadRelaxed() *T {
	return a.v.Load()
}

// LoadAcquire provides the same guarantees as [Pointer.Load].
//
//go:nosplit
func (a *Pointer[T]) LoadAcquire() *T {
	return a.v.Load()
}

// Store atomically stores val.
//
//go:nosplit
func (a *Pointer[T]) Store(val *T) {
	a.v.Store(val)
}

// StoreRelaxed provides the same guarantees as [Pointer.Store].
//
//go:nosplit
func (a *Pointer[T]) StoreRelaxed(val *T) {
	a.v.Store(val)
}

// StoreRelease provides the same guarantees as [Pointer.Store].
//
//go:nosplit
func (a *Pointer[T]) StoreRelease(val *T) {
	a.v.Store(val)
}

// Swap atomically stores new and returns the previous pointer.
//
//go:nosplit
func (a *Pointer[T]) Swap(new *T) *T {
	return a.v.Swap(new)
}

// SwapRelaxed provides the same guarantees as [Pointer.Swap].
//
//go:nosplit
func (a *Pointer[T]) SwapRelaxed(new *T) *T {
	return a.v.Swap(new)
}

// SwapAcquire provides the same guarantees as [Pointer.Swap].
//
//go:nosplit
func (a *Pointer[T]) SwapAcquire(new *T) *T {
	return a.v.Swap(new)
}

// SwapRelease provides the same guarantees as [Pointer.Swap].
//
//go:nosplit
func (a *Pointer[T]) SwapRelease(new *T) *T {
	return a.v.Swap(new)
}

// SwapAcqRel provides the same guarantees as [Pointer.Swap].
//
//go:nosplit
func (a *Pointer[T]) SwapAcqRel(new *T) *T {
	return a.v.Swap(new)
}

// CompareAndSwap atomically replaces old with new and reports whether it succeeded.
//
//go:nosplit
func (a *Pointer[T]) CompareAndSwap(old, new *T) bool {
	return a.v.CompareAndSwap(old, new)
}

// CompareAndSwapRelaxed provides the same guarantees as [Pointer.CompareAndSwap].
//
//go:nosplit
func (a *Pointer[T]) CompareAndSwapRelaxed(old, new *T) bool {
	return a.v.CompareAndSwap(old, new)
}

// CompareAndSwapAcquire provides the same guarantees as [Pointer.CompareAndSwap].
//
//go:nosplit
func (a *Pointer[T]) CompareAndSwapAcquire(old, new *T) bool {
	return a.v.CompareAndSwap(old, new)
}

// CompareAndSwapRelease provides the same guarantees as [Pointer.CompareAndSwap].
//
//go:nosplit
func (a *Pointer[T]) CompareAndSwapRelease(old, new *T) bool {
	return a.v.CompareAndSwap(old, new)
}

// CompareAndSwapAcqRel provides the same guarantees as [Pointer.CompareAndSwap].
//
//go:nosplit
func (a *Pointer[T]) CompareAndSwapAcqRel(old, new *T) bool {
	return a.v.CompareAndSwap(old, new)
}

// CompareExchange atomically replaces old with new if the current pointer equals old.
// It returns the observed pointer. A return value equal to old indicates success.
// It may retry if another writer changes the pointer between the load and the swap.
//
//go:nosplit
func (a *Pointer[T]) CompareExchange(old, new *T) *T {
	for {
		prev := a.v.Load()
		if prev != old || a.v.CompareAndSwap(old, new) {
			return prev
		}
	}
}

// CompareExchangeRelaxed provides the same guarantees as [Pointer.CompareExchange].
//
//go:nosplit
func (a *Pointer[T]) CompareExchangeRelaxed(old, new *T) *T {
	return a.CompareExchange(old, new)
}

// CompareExchangeAcquire provides the same guarantees as [Pointer.CompareExchange].
//
//go:nosplit
func (a *Pointer[T]) CompareExchangeAcquire(old, new *T) *T {
	return a.CompareExchange(old, new)
}

// CompareExchangeRelease provides the same guarantees as [Pointer.CompareExchange].
//
//go:nosplit
func (a *Pointer[T]) CompareExchangeRelease(old, new *T) *T {
	return a.CompareExchange(old, new)
}

// CompareExchangeAcqRel provides the same guarantees as [Pointer.CompareExchange].
//
//go:nosplit
func (a *Pointer[T]) CompareExchangeAcqRel(old, new *T) *T {
	return a.CompareExchange(old, new)
}
