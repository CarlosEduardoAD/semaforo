package testes_test

import (
	"runtime"
	"sync"
	"testing"
)

func TestWeighted_ConcurrentWorkRespectsCapacity(t *testing.T) {
	testImplementations(t, func(t *testing.T, impl implementation) {
		// Given
		const capacity = 5
		sem := impl.new(capacity)
		var mu sync.Mutex
		var occupied int64
		var wg sync.WaitGroup
		start := make(chan struct{})
		for worker := range 12 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				weight := int64(worker%3 + 1)
				for range 100 {
					if err := sem.Acquire(t.Context(), weight); err != nil {
						t.Error(err)
						return
					}
					mu.Lock()
					occupied += weight
					if occupied > capacity {
						t.Errorf("occupied weight %d exceeds capacity %d", occupied, capacity)
					}
					mu.Unlock()
					runtime.Gosched()
					mu.Lock()
					occupied -= weight
					mu.Unlock()
					sem.Release(weight)
				}
			}()
		}

		// When
		close(start)
		wg.Wait()

		// Then
		if !sem.TryAcquire(capacity) {
			t.Fatal("concurrent work leaked capacity")
		}
		sem.Release(capacity)
	})
}
