package tests_test

import (
	"context"
	"testing"
	"testing/synctest"

	"go.uber.org/goleak"
	upstream "golang.org/x/sync/semaphore"

	local "github.com/CarlosEduardoAD/semaforo"
)

type weightedSemaphore interface {
	Acquire(context.Context, int64) error
	TryAcquire(int64) bool
	Release(int64)
}

type implementation struct {
	name string
	new  func(int64) weightedSemaphore
}

var implementations = []implementation{
	{"local", func(n int64) weightedSemaphore { return local.NewWeighted(n) }},
	{"upstream", func(n int64) weightedSemaphore { return upstream.NewWeighted(n) }},
}

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func testImplementations(t *testing.T, scenario func(*testing.T, implementation)) {
	t.Helper()
	for _, impl := range implementations {
		t.Run(impl.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				scenario(t, impl)
			})
		})
	}
}
