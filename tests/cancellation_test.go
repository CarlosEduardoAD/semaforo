package testes_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestWeighted_DeadlineRestoresQueue(t *testing.T) {
	testImplementations(t, func(t *testing.T, impl implementation) {
		// Given: synctest advances virtual time while Acquire waits.
		sem := impl.new(1)
		if err := sem.Acquire(t.Context(), 1); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		// When
		err := sem.Acquire(ctx, 1)

		// Then
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Acquire returned %v, want context.DeadlineExceeded", err)
		}
		sem.Release(1)
		if !sem.TryAcquire(1) {
			t.Fatal("expired waiter remained in the queue")
		}
		sem.Release(1)
	})
}

func TestWeighted_CancelBeforeReleasePreservesCapacity(t *testing.T) {
	testImplementations(t, func(t *testing.T, impl implementation) {
		// Given
		sem := impl.new(2)
		if err := sem.Acquire(t.Context(), 1); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- sem.Acquire(ctx, 2) }()
		synctest.Wait()

		// When: cancellation happens before enough capacity is available.
		cancel()
		sem.Release(1)

		// Then
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("Acquire returned %v, want context.Canceled", err)
		}
		if !sem.TryAcquire(2) {
			t.Fatal("cancellation leaked capacity")
		}
		sem.Release(2)
	})
}

func TestWeighted_ConcurrentCancelAndReleasePreserveCapacity(t *testing.T) {
	testImplementations(t, func(t *testing.T, impl implementation) {
		for range 100 {
			// Given
			sem := impl.new(1)
			if err := sem.Acquire(t.Context(), 1); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan error, 1)
			go func() { done <- sem.Acquire(ctx, 1) }()
			synctest.Wait()
			start := make(chan struct{})
			var wg sync.WaitGroup
			wg.Add(2)
			go func() { defer wg.Done(); <-start; cancel() }()
			go func() { defer wg.Done(); <-start; sem.Release(1) }()

			// When
			close(start)
			err := <-done
			wg.Wait()

			// Then: either result is valid for overlapping operations.
			if err == nil {
				sem.Release(1)
			} else if !errors.Is(err, context.Canceled) {
				t.Fatalf("Acquire returned unexpected error: %v", err)
			}
			if !sem.TryAcquire(1) {
				t.Fatal("concurrent cancellation leaked capacity")
			}
			if sem.TryAcquire(1) {
				t.Fatal("concurrent cancellation duplicated capacity")
			}
			sem.Release(1)
		}
	})
}
