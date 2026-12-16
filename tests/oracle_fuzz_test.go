package tests_test

import (
	"context"
	"errors"
	"testing"

	upstream "golang.org/x/sync/semaphore"

	local "github.com/CarlosEduardoAD/semaforo"
)

func FuzzWeightedMatchesOracle(f *testing.F) {
	f.Add([]byte{3, 2, 2, 65, 193, 128, 66})
	f.Add([]byte{0, 0, 1, 64, 128, 192})
	f.Add([]byte{16, 16, 1, 80, 207, 144})
	f.Fuzz(checkOracleHistory)
}

func checkOracleHistory(t *testing.T, operations []byte) {
	// Given: a valid sequential history with bounded size and weights.
	if len(operations) == 0 {
		return
	}
	if len(operations) > 4096 {
		operations = operations[:4096]
	}
	size := int64(operations[0] % 17)
	candidate, oracle := local.NewWeighted(size), upstream.NewWeighted(size)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var held int64

	// When: execute the same operations against both implementations.
	for step, operation := range operations[1:] {
		weight := int64(operation&63) % (size + 2)
		switch operation >> 6 {
		case 0:
			got, want := candidate.TryAcquire(weight), oracle.TryAcquire(weight)
			// Then
			if got != want {
				t.Fatalf("step %d: TryAcquire(%d) = %v, oracle %v", step, weight, got, want)
			}
			if got {
				held += weight
			}
		case 1:
			weight %= held + 1
			candidate.Release(weight)
			oracle.Release(weight)
			held -= weight
		case 2:
			got, want := candidate.Acquire(ctx, weight), oracle.Acquire(ctx, weight)
			if !errors.Is(got, want) {
				t.Fatalf("step %d: canceled Acquire = %v, oracle %v", step, got, want)
			}
		case 3:
			weight %= size - held + 1
			got, want := candidate.Acquire(t.Context(), weight), oracle.Acquire(t.Context(), weight)
			if got != nil || want != nil {
				t.Fatalf("step %d: available Acquire = %v, oracle %v", step, got, want)
			}
			held += weight
		}
	}

	candidate.Release(held)
	oracle.Release(held)
	if !candidate.TryAcquire(size) || !oracle.TryAcquire(size) {
		t.Fatal("history leaked capacity")
	}
	candidate.Release(size)
	oracle.Release(size)
}
