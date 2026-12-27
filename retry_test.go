package igmarkets

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestRetryWithBackoff_RetriesUntilSuccess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const failures = 20
		errFail := errors.New("fail")
		start := time.Now()
		calls := 0
		var waits []time.Duration
		var total time.Duration

		err := retryWithBackoff(t.Context(), func() error {
			calls++
			if calls <= failures {
				return errFail
			}
			return nil
		}, func(err error, wait time.Duration) {
			if !errors.Is(err, errFail) {
				t.Errorf("notify got %v", err)
			}
			waits = append(waits, wait)
			total += wait
		})

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if calls != failures+1 || len(waits) != failures {
			t.Fatalf("got %d calls and %d waits", calls, len(waits))
		}
		if elapsed := time.Since(start); elapsed != total {
			t.Errorf("slept %s, announced %s", elapsed, total)
		}

		interval := 500 * time.Millisecond
		for i, wait := range waits {
			if wait < interval/2 || wait > interval*3/2 {
				t.Errorf("wait %d = %s, want %s +/- 50%%", i, wait, interval)
			}
			interval = min(interval*3/2, 10*time.Second)
		}
	})
}

func TestRetryWithBackoff_StopsWhenCancelledWhileWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		calls := 0

		err := retryWithBackoff(ctx, func() error {
			calls++
			return errors.New("fail")
		}, func(error, time.Duration) {})

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got %v", err)
		}
		if calls != 1 {
			t.Errorf("got %d calls, want 1", calls)
		}
	})
}

func TestRetryWithBackoff_StopsWhenCancelledDuringOperation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())

	err := retryWithBackoff(ctx, func() error {
		cancel()
		return errors.New("fail")
	}, func(error, time.Duration) {
		t.Error("notify called after cancellation")
	})

	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}
