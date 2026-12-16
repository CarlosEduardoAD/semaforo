package testes_test

import (
	"context"
	"errors"
	"testing"
)

func BenchmarkAcquireRelease(b *testing.B) {
	for _, impl := range implementations {
		b.Run(impl.name, func(b *testing.B) {
			sem := impl.new(1)
			ctx := b.Context()
			b.ReportAllocs()
			for b.Loop() {
				if err := sem.Acquire(ctx, 1); err != nil {
					b.Fatal(err)
				}
				sem.Release(1)
			}
		})
	}
}

func BenchmarkParallelAcquireRelease(b *testing.B) {
	cases := []struct {
		name   string
		size   int64
		weight int64
	}{
		{"capacity=1/weight=1", 1, 1},
		{"capacity=8/weight=1", 8, 1},
		{"capacity=8/weight=4", 8, 4},
		{"capacity=64/weight=1", 64, 1},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			for _, impl := range implementations {
				b.Run(impl.name, func(b *testing.B) {
					sem := impl.new(tc.size)
					ctx := b.Context()
					b.SetParallelism(4)
					b.ReportAllocs()
					b.ResetTimer()
					b.RunParallel(func(pb *testing.PB) {
						for pb.Next() {
							if err := sem.Acquire(ctx, tc.weight); err != nil {
								b.Error(err)
								return
							}
							sem.Release(tc.weight)
						}
					})
				})
			}
		})
	}
}

func BenchmarkCanceledAcquire(b *testing.B) {
	for _, impl := range implementations {
		b.Run(impl.name, func(b *testing.B) {
			sem := impl.new(1)
			ctx, cancel := context.WithCancel(b.Context())
			cancel()
			b.ReportAllocs()
			for b.Loop() {
				if err := sem.Acquire(ctx, 1); !errors.Is(err, context.Canceled) {
					b.Fatalf("Acquire returned %v, want context.Canceled", err)
				}
			}
		})
	}
}
