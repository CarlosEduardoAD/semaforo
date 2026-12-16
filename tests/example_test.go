package tests_test

import (
	"context"
	"fmt"

	semaphore "github.com/CarlosEduardoAD/semaforo"
)

func Example() {
	sem := semaphore.NewWeighted(3)
	if err := sem.Acquire(context.Background(), 2); err != nil {
		fmt.Println(err)
		return
	}
	defer sem.Release(2)
	fmt.Println(sem.TryAcquire(2))
	// Output: false
}
