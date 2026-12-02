package discovery_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	pptdiscovery "github.com/pandorafms/pandoraplugintools-go/pkg/discovery"
)

func TestNormalizeWorkers(t *testing.T) {
	cases := []struct {
		name    string
		workers int
		targets int
		want    int
	}{
		{"more workers than targets is capped", 8, 3, 3},
		{"zero workers becomes one", 0, 3, 1},
		{"negative workers becomes one", -4, 3, 1},
		{"within range is kept", 2, 5, 2},
		{"no targets still yields one", 4, 0, 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := pptdiscovery.NormalizeWorkers(tc.workers, tc.targets)
			if got != tc.want {
				t.Fatalf("NormalizeWorkers(%d, %d) = %d, want %d", tc.workers, tc.targets, got, tc.want)
			}
		})
	}
}

func TestRunPoolReturnsResultsInTargetOrder(t *testing.T) {
	targets := []int{0, 1, 2, 3, 4, 5, 6, 7}

	// Earlier targets sleep longer so completion order is the reverse of the
	// input order: the returned slice must still follow the input order.
	results := pptdiscovery.RunPool(context.Background(), targets, 4,
		func(_ context.Context, index int, target int) (int, error) {
			time.Sleep(time.Duration(len(targets)-index) * 5 * time.Millisecond)
			return target * 10, nil
		})

	if len(results) != len(targets) {
		t.Fatalf("expected %d results, got %d", len(targets), len(results))
	}
	for i, r := range results {
		if r.Index != i {
			t.Fatalf("result %d has index %d", i, r.Index)
		}
		if r.Err != nil {
			t.Fatalf("result %d unexpected error: %v", i, r.Err)
		}
		if r.Value != i*10 {
			t.Fatalf("result %d value = %d, want %d", i, r.Value, i*10)
		}
	}
}

func TestRunPoolNeverExceedsWorkerLimit(t *testing.T) {
	const workers = 3

	var inFlight, peak atomic.Int32

	pptdiscovery.RunPool(context.Background(), make([]struct{}, 20), workers,
		func(_ context.Context, _ int, _ struct{}) (struct{}, error) {
			cur := inFlight.Add(1)
			for {
				old := peak.Load()
				if cur <= old || peak.CompareAndSwap(old, cur) {
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
			inFlight.Add(-1)
			return struct{}{}, nil
		})

	if got := peak.Load(); got > workers {
		t.Fatalf("peak concurrency %d exceeded %d workers", got, workers)
	}
	if got := peak.Load(); got < 2 {
		t.Fatalf("expected real concurrency, peak was %d", got)
	}
}

func TestRunPoolSingleWorkerIsSequential(t *testing.T) {
	var inFlight, peak atomic.Int32

	pptdiscovery.RunPool(context.Background(), make([]int, 6), 1,
		func(_ context.Context, _ int, _ int) (int, error) {
			cur := inFlight.Add(1)
			if cur > peak.Load() {
				peak.Store(cur)
			}
			time.Sleep(2 * time.Millisecond)
			inFlight.Add(-1)
			return 0, nil
		})

	if got := peak.Load(); got != 1 {
		t.Fatalf("workers=1 must be sequential, peak was %d", got)
	}
}

func TestRunPoolIsolatesTargetErrors(t *testing.T) {
	boom := errors.New("target 2 down")

	results := pptdiscovery.RunPool(context.Background(), []int{0, 1, 2, 3}, 2,
		func(_ context.Context, index int, _ int) (string, error) {
			if index == 2 {
				return "", boom
			}
			return "ok", nil
		})

	for i, r := range results {
		if i == 2 {
			if !errors.Is(r.Err, boom) {
				t.Fatalf("result 2 should carry the target error, got %v", r.Err)
			}
			continue
		}
		if r.Err != nil || r.Value != "ok" {
			t.Fatalf("result %d must be unaffected by target 2, got %+v", i, r)
		}
	}
}

func TestRunPoolRecoversFromPanic(t *testing.T) {
	results := pptdiscovery.RunPool(context.Background(), []int{0, 1, 2}, 2,
		func(_ context.Context, index int, _ int) (int, error) {
			if index == 1 {
				panic("collector exploded")
			}
			return index, nil
		})

	if results[1].Err == nil {
		t.Fatal("a panicking target must surface as an error")
	}
	if results[0].Err != nil || results[2].Err != nil {
		t.Fatalf("other targets must survive a panic: %+v", results)
	}
}

func TestRunPoolCancellationMarksPendingTargets(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	results := pptdiscovery.RunPool(ctx, make([]int, 10), 1,
		func(_ context.Context, index int, _ int) (int, error) {
			if index == 0 {
				cancel()
			}
			return index, nil
		})

	if results[0].Err != nil {
		t.Fatalf("target 0 ran before cancellation, got %v", results[0].Err)
	}
	for i := 1; i < len(results); i++ {
		if !errors.Is(results[i].Err, context.Canceled) {
			t.Fatalf("pending target %d should report context.Canceled, got %v", i, results[i].Err)
		}
	}
}

func TestRunPoolWithNoTargetsReturnsEmpty(t *testing.T) {
	results := pptdiscovery.RunPool(context.Background(), []int{}, 4,
		func(_ context.Context, _ int, _ int) (int, error) {
			t.Fatal("fn must not run without targets")
			return 0, nil
		})

	if len(results) != 0 {
		t.Fatalf("expected no results, got %d", len(results))
	}
}
