package tests_test

import (
	"testing"
	"testing/synctest"

	semaphore "github.com/CarlosEduardoAD/semaforo"
)

func TestWeighted_RejectedReleasePreservesCapacity(t *testing.T) {
	const maxWeight int64 = 1<<63 - 1
	cases := []struct {
		name     string
		capacity int64
		held     int64
		release  int64
	}{
		{"unacquired", 3, 0, 1},
		{"partially_acquired", 3, 1, 2},
		{"fully_acquired", 3, 3, 4},
		{"zero_capacity", 0, 0, 1},
		{"negative_weight", 3, 1, -1},
		{"maximum_release", 3, 1, maxWeight},
		{"maximum_capacity", maxWeight, maxWeight - 1, maxWeight},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			sem := semaphore.NewWeighted(tc.capacity)
			if err := sem.Acquire(t.Context(), tc.held); err != nil {
				t.Fatal(err)
			}

			// When
			expectReleasePanic(t, sem, tc.release)

			// Then: the same capacity remains available after recovering the panic.
			available := tc.capacity - tc.held
			if sem.TryAcquire(available + 1) {
				t.Fatal("rejected release created capacity")
			}
			if !sem.TryAcquire(available) {
				t.Fatal("rejected release consumed capacity")
			}
			sem.Release(tc.capacity)
			if !sem.TryAcquire(tc.capacity) {
				t.Fatal("semaphore could not be reused after a rejected release")
			}
			sem.Release(tc.capacity)
		})
	}
}

func TestWeighted_RejectedReleasePreservesQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Given: two waiters queued in a known order behind a full semaphore.
		sem := semaphore.NewWeighted(3)
		if err := sem.Acquire(t.Context(), 3); err != nil {
			t.Fatal(err)
		}
		first := make(chan error, 1)
		second := make(chan error, 1)
		go func() { first <- sem.Acquire(t.Context(), 2) }()
		synctest.Wait()
		go func() { second <- sem.Acquire(t.Context(), 1) }()
		synctest.Wait()

		// When
		expectReleasePanic(t, sem, 4)

		// Then: neither waiter is admitted until a valid release supplies capacity.
		synctest.Wait()
		if len(first) != 0 || len(second) != 0 {
			t.Fatal("rejected release admitted a queued request")
		}
		sem.Release(2)
		if err := <-first; err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if len(second) != 0 {
			t.Fatal("rejected release changed queue order or capacity")
		}
		sem.Release(2)
		if err := <-second; err != nil {
			t.Fatal(err)
		}
		sem.Release(2)
		if !sem.TryAcquire(3) {
			t.Fatal("queue processing leaked capacity after a rejected release")
		}
		sem.Release(3)
	})
}

func expectReleasePanic(t *testing.T, sem *semaphore.Weighted, weight int64) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Error("invalid release did not panic")
		}
	}()
	sem.Release(weight)
}
