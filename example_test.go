// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package atomix_test

import (
	"fmt"

	"code.hybscloud.com/atomix"
)

// Count bytes without using the total as a readiness signal.
func ExampleUint64_AddRelaxed() {
	var bytes atomix.Uint64
	fmt.Println(bytes.AddRelaxed(64))
	fmt.Println(bytes.AddRelaxed(128))
	// Output:
	// 64
	// 192
}

// Step through a one-time handoff before and after publication.
func ExampleBool() {
	var message string
	var ready atomix.Bool
	tryRead := func() (string, bool) {
		if !ready.LoadAcquire() {
			return "", false
		}
		return message, true
	}

	message = "ping"
	// The producer has written the message but has yet to publish it.
	_, ok := tryRead()
	fmt.Println(ok)

	ready.StoreRelease(true)
	fmt.Println(tryRead())
	// Output:
	// false
	// ping true
}

func ExampleUint32_CompareExchange() {
	var free atomix.Uint32
	free.Store(2)
	want := free.Load()
	// Another caller takes a slot between the load and the first attempt.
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
	// Output:
	// true
	// retry 1
	// remaining 0
}

// Replace the configuration while a reader holds the previous snapshot.
func ExamplePointer() {
	type Config struct{ Limit int }
	var current atomix.Pointer[Config]
	current.Store(&Config{Limit: 8})
	snapshot := current.Load()

	current.Store(&Config{Limit: 16})
	fmt.Println(snapshot.Limit, current.Load().Limit)
	// Output: 8 16
}

// Publish a prefix when the layout already defines the tail as a uint32.
func ExampleMemoryOrder() {
	var slots [2]uint32
	var tail uint32
	slots[0] = 42
	atomix.Release.StoreUint32(&tail, 1)

	n := atomix.Acquire.LoadUint32(&tail)
	fmt.Println(slots[:n])
	// Output: [42]
}

// The buffer has room for a 16-byte value and up to 15 bytes of padding.
func ExamplePlaceAlignedUint128() {
	buf := make([]byte, 31)
	_, v := atomix.PlaceAlignedUint128(buf, 0)
	v.Store(^uint64(0), 0)

	// The first addition carries into the high word and returns the new pair.
	fmt.Println(v.Add(1, 0))
	// The second returns the old pair, so both calls print the same value.
	fmt.Println(atomix.Relaxed.AddUint128(v, 1, 0))
	fmt.Println(v.Load())
	// Output:
	// 0 1
	// 0 1
	// 1 1
}
