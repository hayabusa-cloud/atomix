# What does the reader need?

If the count is the whole result, use [`AddRelaxed`](../example_test.go). If observing the count lets a reader access a buffer, identify the operation that makes those bytes visible.

- **One writer, one message.** Finish writing the payload, then call `ready.StoreRelease(true)`. A reader that sees `false` from `ready.LoadAcquire()` leaves the payload untouched. A reader that sees this writer’s `true` can read it.
- **Reusable slot.** A ticket reserves a position. The producer still has to publish the completed slot. Before overwriting it, wait for the consumer to signal that it has finished reading. Distinguish successive uses of the slot when an old observation could survive reuse.
- **Immutable snapshot.** Build a new value and publish it with `Pointer[T].Store`. Load once per read so all fields come from the same snapshot. Existing readers can finish with the old one.

In the [handoff](../README.md#usage), the first read returns `false` even though the producer has already written `"ping"`. For a reusable slot, test the opposite delay too. Pause a reader before its last access and check that the producer cannot overwrite the slot.
