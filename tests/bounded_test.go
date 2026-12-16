package tests_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	semaphore "github.com/CarlosEduardoAD/semaforo"
)

func TestWeighted_QueueLimitZeroAllowsOnlyImmediateAcquisition(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Given
		sem := semaphore.NewWeightedWithQueueLimit(1, 0)
		if err := acquireImmediately(t, sem, 1); err != nil {
			t.Fatal(err)
		}
		// When
		rejectionErr := acquireImmediately(t, sem, 1)
		// Then
		if !errors.Is(rejectionErr, semaphore.ErrQueueFull) {
			t.Fatalf("Acquire = %v, want ErrQueueFull", rejectionErr)
		}
		if sem.TryAcquire(1) {
			t.Fatal("rejection changed occupied capacity")
		}
		sem.Release(1)
		if err := acquireImmediately(t, sem, 1); err != nil {
			t.Fatalf("released capacity was unavailable: %v", err)
		}
		sem.Release(1)
	})
}

func TestWeighted_QueueLimitRejectionPreservesFIFO(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Given: a heavy head blocks a lighter waiter despite one free unit.
		sem := semaphore.NewWeightedWithQueueLimit(2, 2)
		if err := sem.Acquire(t.Context(), 1); err != nil {
			t.Fatal(err)
		}
		first, second := make(chan error, 1), make(chan error, 1)
		go func() { first <- sem.Acquire(t.Context(), 2) }()
		synctest.Wait()
		go func() { second <- sem.Acquire(t.Context(), 1) }()
		synctest.Wait()
		// When
		rejectionErr := acquireImmediately(t, sem, 1)
		// Then
		if !errors.Is(rejectionErr, semaphore.ErrQueueFull) {
			t.Fatalf("Acquire = %v, want ErrQueueFull", rejectionErr)
		}
		if sem.TryAcquire(1) {
			t.Fatal("TryAcquire bypassed queued requests")
		}
		sem.Release(1)
		if err := <-first; err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if len(second) != 0 {
			t.Fatal("rejection changed capacity or queue order")
		}
		sem.Release(2)
		if err := <-second; err != nil {
			t.Fatal(err)
		}
		sem.Release(1)
		if !sem.TryAcquire(2) {
			t.Fatal("rejection leaked capacity")
		}
		sem.Release(2)
	})
}

func TestWeighted_QueueLimitRejectsOversizedRequests(t *testing.T) {
	for _, tc := range []struct {
		name  string
		limit int
	}{{"zero_waiters", 0}, {"two_waiters", 2}} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Given
				sem := semaphore.NewWeightedWithQueueLimit(1, tc.limit)
				// When
				err := acquireImmediately(t, sem, 2)
				// Then
				if !errors.Is(err, semaphore.ErrWeightExceedsCapacity) {
					t.Fatalf("Acquire = %v, want ErrWeightExceedsCapacity", err)
				}
				if !sem.TryAcquire(1) {
					t.Fatal("oversized request consumed capacity or entered the queue")
				}
				sem.Release(1)
			})
		})
	}
}

func TestWeighted_QueueLimitPrefersCanceledContext(t *testing.T) {
	// Given
	sem := semaphore.NewWeightedWithQueueLimit(0, 0)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	// When
	err := sem.Acquire(ctx, 1)
	// Then
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Acquire = %v, want context.Canceled", err)
	}
}

func TestWeighted_QueueLimitOversizedErrorPrecedesFullQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Given
		sem := semaphore.NewWeightedWithQueueLimit(1, 1)
		if err := sem.Acquire(t.Context(), 1); err != nil {
			t.Fatal(err)
		}
		queued := make(chan error, 1)
		go func() { queued <- sem.Acquire(t.Context(), 1) }()
		synctest.Wait()
		// When
		oversizedErr := acquireImmediately(t, sem, 2)
		// Then
		if !errors.Is(oversizedErr, semaphore.ErrWeightExceedsCapacity) {
			t.Fatalf("Acquire = %v, want ErrWeightExceedsCapacity", oversizedErr)
		}
		sem.Release(1)
		if err := <-queued; err != nil {
			t.Fatal(err)
		}
		sem.Release(1)
	})
}

func TestWeighted_QueueLimitAcceptsZeroWeightAndCapacity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Given
		sem := semaphore.NewWeightedWithQueueLimit(0, 0)
		// When
		err := acquireImmediately(t, sem, 0)
		// Then
		if err != nil {
			t.Fatal(err)
		}
		sem.Release(0)
	})
}

func TestWeighted_QueueLimitRejectsNegativeConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name     string
		capacity int64
		limit    int
	}{{"capacity", -1, 1}, {"queue_limit", 1, -1}} {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			defer func() {
				// Then
				if recover() == nil {
					t.Fatal("negative configuration did not panic")
				}
			}()
			// When
			semaphore.NewWeightedWithQueueLimit(tc.capacity, tc.limit)
		})
	}
}

// acquireImmediately observes nonblocking behavior inside a synctest bubble.
// Cancel and join an unexpectedly blocked acquisition before failing the test.
func acquireImmediately(t *testing.T, sem *semaphore.Weighted, weight int64) error {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- sem.Acquire(ctx, weight) }()
	synctest.Wait()
	select {
	case err := <-done:
		return err
	default:
		cancel()
		<-done
		t.Fatal("Acquire waited instead of returning immediately")
		return nil
	}
}
