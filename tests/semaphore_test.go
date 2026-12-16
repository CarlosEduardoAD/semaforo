package testes_test

import (
	"context"
	"errors"
	"testing"
)

func TestWeighted_RespectsCapacity(t *testing.T) {
	testImplementations(t, func(t *testing.T, impl implementation) {
		// Given
		sem := impl.new(3)
		if err := sem.Acquire(t.Context(), 2); err != nil {
			t.Fatal(err)
		}
		defer sem.Release(2)

		// When
		acquired := sem.TryAcquire(2)

		// Then
		if acquired {
			sem.Release(2)
			t.Fatal("acquisition exceeded available capacity")
		}
		if !sem.TryAcquire(1) {
			t.Fatal("failed acquisition consumed capacity")
		}
		sem.Release(1)
	})
}

func TestWeighted_ReusesReleasedCapacity(t *testing.T) {
	testImplementations(t, func(t *testing.T, impl implementation) {
		// Given
		sem := impl.new(3)
		if err := sem.Acquire(t.Context(), 3); err != nil {
			t.Fatal(err)
		}

		// When
		sem.Release(3)

		// Then
		if !sem.TryAcquire(3) {
			t.Fatal("released capacity was not available")
		}
		sem.Release(3)
	})
}

func TestWeighted_AcceptsZeroWeightAndCapacity(t *testing.T) {
	testImplementations(t, func(t *testing.T, impl implementation) {
		// Given
		sem := impl.new(0)

		// When
		err := sem.Acquire(t.Context(), 0)
		// Then
		if err != nil {
			t.Fatal(err)
		}
		sem.Release(0)
		if !sem.TryAcquire(0) || sem.TryAcquire(1) {
			t.Fatal("zero-capacity semaphore admitted a positive weight or rejected zero")
		}
	})
}

func TestWeighted_CanceledContextPreservesCapacity(t *testing.T) {
	testImplementations(t, func(t *testing.T, impl implementation) {
		// Given
		sem := impl.new(2)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		// When
		err := sem.Acquire(ctx, 1)

		// Then
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Acquire returned %v, want context.Canceled", err)
		}
		if !sem.TryAcquire(2) {
			t.Fatal("canceled acquisition consumed capacity")
		}
		sem.Release(2)
	})
}

func TestWeighted_PanicsOnInvalidUse(t *testing.T) {
	cases := []struct {
		name string
		call func(context.Context, implementation) error
	}{
		{"negative_capacity", func(_ context.Context, impl implementation) error {
			impl.new(-1)
			return nil
		}},
		{"negative_acquire", func(ctx context.Context, impl implementation) error {
			return impl.new(1).Acquire(ctx, -1)
		}},
		{"negative_try_acquire", func(_ context.Context, impl implementation) error {
			impl.new(1).TryAcquire(-1)
			return nil
		}},
		{"negative_release", func(_ context.Context, impl implementation) error {
			impl.new(1).Release(-1)
			return nil
		}},
		{"excess_release", func(_ context.Context, impl implementation) error {
			impl.new(1).Release(1)
			return nil
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testImplementations(t, func(t *testing.T, impl implementation) {
				// Given
				defer func() {
					// Then
					if recover() == nil {
						t.Fatal("invalid operation did not panic")
					}
				}()
				// When
				if err := tc.call(t.Context(), impl); err != nil {
					t.Errorf("invalid operation returned an error instead of panicking: %v", err)
				}
			})
		})
	}
}
