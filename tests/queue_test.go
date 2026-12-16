package testes_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
)

func TestWeighted_QueuePreservesArrivalOrder(t *testing.T) {
	testImplementations(t, func(t *testing.T, impl implementation) {
		// Given: the first waiter needs two units, the second only one.
		sem := impl.new(2)
		if err := sem.Acquire(t.Context(), 1); err != nil {
			t.Fatal(err)
		}
		first := make(chan error, 1)
		second := make(chan error, 1)
		go func() { first <- sem.Acquire(t.Context(), 2) }()
		synctest.Wait()
		go func() { second <- sem.Acquire(t.Context(), 1) }()
		synctest.Wait()

		// When: one unit is free, but the head needs two.
		overtook := sem.TryAcquire(1)

		// Then: neither TryAcquire nor a smaller waiter may bypass the head.
		if overtook || len(first) != 0 || len(second) != 0 {
			t.Fatal("a request bypassed the queue")
		}
		sem.Release(1)
		if err := <-first; err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if len(second) != 0 {
			t.Fatal("second waiter acquired before capacity was released")
		}
		sem.Release(2)
		if err := <-second; err != nil {
			t.Fatal(err)
		}
		sem.Release(1)
	})
}

func TestWeighted_CancelingHeadUnblocksNextWaiter(t *testing.T) {
	testImplementations(t, func(t *testing.T, impl implementation) {
		// Given
		sem := impl.new(2)
		if err := sem.Acquire(t.Context(), 1); err != nil {
			t.Fatal(err)
		}
		defer sem.Release(1)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		first := make(chan error, 1)
		second := make(chan error, 1)
		go func() { first <- sem.Acquire(ctx, 2) }()
		synctest.Wait()
		go func() { second <- sem.Acquire(t.Context(), 1) }()
		synctest.Wait()

		// When
		cancel()

		// Then
		if err := <-first; !errors.Is(err, context.Canceled) {
			t.Fatalf("head returned %v, want context.Canceled", err)
		}
		if err := <-second; err != nil {
			t.Fatal(err)
		}
		sem.Release(1)
	})
}

func TestWeighted_OversizedRequestDoesNotBlockQueue(t *testing.T) {
	testImplementations(t, func(t *testing.T, impl implementation) {
		// Given
		sem := impl.new(2)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- sem.Acquire(ctx, 3) }()
		synctest.Wait()

		// When
		acquired := sem.TryAcquire(2)

		// Then
		if !acquired {
			t.Fatal("oversized request blocked usable capacity")
		}
		sem.Release(2)
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("oversized request returned %v, want context.Canceled", err)
		}
	})
}
