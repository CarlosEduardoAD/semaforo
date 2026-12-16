package tests_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	semaphore "github.com/CarlosEduardoAD/semaforo"
)

func TestWeighted_QueueLimitCancellationFreesSlot(t *testing.T) {
	for index, name := range []string{"head", "middle", "tail"} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				checkQueueSlotAfterCancellation(t, index)
			})
		})
	}
}

func checkQueueSlotAfterCancellation(t *testing.T, index int) {
	t.Helper()
	// Given: three waiters fill the queue behind one active acquisition.
	sem := semaphore.NewWeightedWithQueueLimit(1, 3)
	if err := sem.Acquire(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	var done [3]chan error
	var cancelers [3]context.CancelFunc
	for i := range done {
		ctx, cancel := context.WithCancel(t.Context())
		cancelers[i] = cancel
		t.Cleanup(cancel)
		done[i] = make(chan error, 1)
		go func() { done[i] <- sem.Acquire(ctx, 1) }()
		synctest.Wait()
	}
	// When
	cancelers[index]()
	// Then: a replacement can queue without bypassing the older waiters.
	if err := <-done[index]; !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled waiter = %v, want context.Canceled", err)
	}
	replacement := make(chan error, 1)
	go func() { replacement <- sem.Acquire(t.Context(), 1) }()
	synctest.Wait()
	if len(replacement) != 0 {
		t.Fatalf("replacement did not wait in the available queue slot: %v", <-replacement)
	}
	if err := acquireImmediately(t, sem, 1); !errors.Is(err, semaphore.ErrQueueFull) {
		t.Fatalf("replacement did not fill the queue: %v", err)
	}
	sem.Release(1)
	for i := range done {
		if i == index {
			continue
		}
		if err := <-done[i]; err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if len(replacement) != 0 {
			t.Fatal("replacement bypassed an older waiter")
		}
		sem.Release(1)
	}
	if err := <-replacement; err != nil {
		t.Fatal(err)
	}
	sem.Release(1)
}

func TestWeighted_QueueLimitGrantFreesSlot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Given
		sem := semaphore.NewWeightedWithQueueLimit(1, 1)
		if err := sem.Acquire(t.Context(), 1); err != nil {
			t.Fatal(err)
		}
		first := make(chan error, 1)
		go func() { first <- sem.Acquire(t.Context(), 1) }()
		synctest.Wait()
		// When: the queued request becomes active and leaves the queue.
		sem.Release(1)
		if err := <-first; err != nil {
			t.Fatal(err)
		}
		// Then: another request can wait while the granted request holds capacity.
		second := make(chan error, 1)
		go func() { second <- sem.Acquire(t.Context(), 1) }()
		synctest.Wait()
		if len(second) != 0 {
			t.Fatalf("second request failed to queue: %v", <-second)
		}
		if err := acquireImmediately(t, sem, 1); !errors.Is(err, semaphore.ErrQueueFull) {
			t.Fatalf("Acquire = %v, want ErrQueueFull", err)
		}
		sem.Release(1)
		if err := <-second; err != nil {
			t.Fatal(err)
		}
		sem.Release(1)
	})
}

func TestWeighted_QueueLimitConcurrentAdmission(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Given
		const attempts, maxWaiters = 10, 2
		sem := semaphore.NewWeightedWithQueueLimit(1, maxWaiters)
		if err := sem.Acquire(t.Context(), 1); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, attempts)
		// When
		for range attempts {
			go func() { done <- sem.Acquire(ctx, 1) }()
		}
		synctest.Wait()
		// Then: checking the limit and enqueueing must be one critical section.
		rejected := len(done)
		if rejected != attempts-maxWaiters {
			t.Errorf("rejected %d requests, want %d", rejected, attempts-maxWaiters)
		}
		for range rejected {
			if err := <-done; !errors.Is(err, semaphore.ErrQueueFull) {
				t.Errorf("rejected request = %v, want ErrQueueFull", err)
			}
		}
		cancel()
		for range attempts - rejected {
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Errorf("queued request = %v, want context.Canceled", err)
			}
		}
		sem.Release(1)
		if !sem.TryAcquire(1) {
			t.Fatal("queue admission or cancellation consumed capacity")
		}
		sem.Release(1)
		t.Logf("[FILA] capacidade=1; limite=%d; tentativas=%d; rejeitadas=%d; canceladas=%d", maxWaiters, attempts, rejected, attempts-rejected)
	})
}
