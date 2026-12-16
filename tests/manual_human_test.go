package tests_test

import (
	"context"
	"fmt"
	"testing"

	semaphore "github.com/CarlosEduardoAD/semaforo"
)

func TestHuman_ShouldBehaviorAsSemaphore(t *testing.T) {
	var semaphoreWeight int64 = 5
	sem := semaphore.NewWeighted(semaphoreWeight)

	newCtx := context.Background()

	if err := sem.Acquire(newCtx, 1); err != nil {
		fmt.Println(err)
		return
	}

	for i := range semaphoreWeight {
		fmt.Printf("Worker numero: %d, ", i)
	}

	defer sem.Release(2)
	fmt.Println(sem.TryAcquire(2))
}
