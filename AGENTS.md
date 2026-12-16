# Project facts

Go 1.26 weighted semaphore library. Module path: `semaforo`; package: `semaphore`.

- `semaphore.go`: local implementation, initially copied from x/sync v0.25.0.
- `UPSTREAM.md`: source provenance and baseline deviations.
- `semaphore.go` must remain the only root Go file; keep the full implementation there.
- `tests/oracle_test.go`: shared contract harness for local and upstream implementations.
- `tests/*_test.go`: conformance, concurrent scenarios, differential fuzzing, benchmarks.
- All test files use package `tests_test` and import the root library.
- Keep the oracle dependency fixed during an experiment.
- Preserve upstream license headers and document intentional behavior changes.
- Never replace the local implementation with an upstream alias or wrapper.
- Keep benchmark timing free of race instrumentation and concurrent benchmark runs.
- Do not add atomics or resize behavior before specifying the changed protocol.
- Test concurrent ordering with synchronization, not wall-clock sleeps.

Commands:

```bash
golangci-lint fmt
golangci-lint run ./...
nilaway ./...
go test -race -shuffle=on -count=1 -timeout=60s ./...
go test -race -run='^$' -fuzz=FuzzWeightedMatchesOracle -fuzztime=10s -parallel=4 -timeout=60s ./tests
go test -run='^$' -bench=. -benchmem -count=10 ./tests
go test -race -coverpkg=. -coverprofile=results/coverage.out ./tests
```
