package discovery

import (
	"context"
	"fmt"
	"sync"
)

// Result is the outcome of processing one target in RunPool.
type Result[R any] struct {
	// Index is the position of the target in the input slice.
	Index int
	// Value is what the work function returned. It is the zero value when
	// Err is not nil.
	Value R
	// Err is the error returned by the work function, a recovered panic, or
	// the context error when the target was never started.
	Err error
}

// NormalizeWorkers clamps a configured worker count to [1, targets], the same
// rule the Python discovery plugins apply to their "threads" parameter. A
// configuration with no targets still yields one worker so callers never have
// to special-case an empty run.
func NormalizeWorkers(workers, targets int) int {
	if workers > targets {
		workers = targets
	}
	if workers < 1 {
		workers = 1
	}
	return workers
}

// RunPool processes every target with fn using at most workers goroutines and
// returns one Result per target, ordered like the input.
//
// Targets are pulled from a shared queue, so a slow target does not leave the
// other workers idle. Failures are isolated: an error or a panic in one target
// is recorded in its Result and never stops the others. When ctx is cancelled,
// targets that were not started report ctx.Err().
//
// fn runs concurrently, so it must not touch shared state. The intended use is
// that fn only collects data and returns it, and the caller then feeds the
// ordered results into Discovery and agent objects from a single goroutine,
// which keeps their non-thread-safe state free of locks and the output
// deterministic. With workers == 1 targets run one at a time, in order.
func RunPool[T, R any](
	ctx context.Context,
	targets []T,
	workers int,
	fn func(ctx context.Context, index int, target T) (R, error),
) []Result[R] {
	results := make([]Result[R], len(targets))
	if len(targets) == 0 {
		return results
	}

	jobs := make(chan int)

	var wg sync.WaitGroup
	for w := 0; w < NormalizeWorkers(workers, len(targets)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				results[i] = runOne(ctx, i, targets[i], fn)
			}
		}()
	}

	for i := range targets {
		if ctx.Err() != nil {
			results[i] = Result[R]{Index: i, Err: ctx.Err()}
			continue
		}
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	return results
}

// runOne runs fn for a single target and converts a panic into an error.
func runOne[T, R any](
	ctx context.Context,
	index int,
	target T,
	fn func(ctx context.Context, index int, target T) (R, error),
) (res Result[R]) {
	res.Index = index

	defer func() {
		if r := recover(); r != nil {
			var zero R
			res.Value = zero
			res.Err = fmt.Errorf("target %d panicked: %v", index, r)
		}
	}()

	res.Value, res.Err = fn(ctx, index, target)
	if res.Err != nil {
		var zero R
		res.Value = zero
	}

	return res
}
