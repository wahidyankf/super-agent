//go:build integration

package host

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestTheRealNetworkHasBothCalls checks that the production network holds its two calls, so the engine can reach a source.
func TestTheRealNetworkHasBothCalls(t *testing.T) {
	t.Parallel()
	n := Network()
	if n.Lookup == nil || n.Dial == nil {
		t.Fatalf("Network() has a nil call")
	}
}

// TestTheRealClockEndsAContextAndWaitsNoLonger checks the real clock on a context that has already ended: a wait returns at
// once with the context's error, and a time limit gives a context that the release function ends. It reads the real clock,
// so it carries the integration tag.
func TestTheRealClockEndsAContextAndWaitsNoLonger(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := (Clock{}).Sleep(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatalf("Sleep on an ended context = %v, want context.Canceled", err)
	}
	limited, release := (Clock{}).WithTimeout(context.Background(), time.Hour)
	release()
	if limited.Err() == nil {
		t.Fatalf("a released time limit context has no error")
	}
	if err := (Clock{}).Sleep(context.Background(), 0); err != nil {
		t.Fatalf("Sleep for no time = %v, want nil", err)
	}
}
