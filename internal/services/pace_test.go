package services

import (
	"context"
	"testing"
	"time"
)

func TestTransferGatePauseBlocksUntilResumeOrCancel(t *testing.T) {
	gate := newTransferGate()
	if err := gate.Wait(context.Background()); err != nil {
		t.Fatalf("idle wait = %v", err)
	}
	gate.Pause()
	if !gate.Paused() {
		t.Fatal("expected paused")
	}

	resumed := make(chan error, 1)
	go func() {
		resumed <- gate.Wait(context.Background())
	}()
	select {
	case err := <-resumed:
		t.Fatalf("wait returned while paused: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	gate.Resume()
	select {
	case err := <-resumed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("resume did not unblock")
	}
	if gate.Paused() {
		t.Fatal("still paused")
	}

	gate.Pause()
	ctx, cancel := context.WithCancel(context.Background())
	cancelled := make(chan error, 1)
	go func() {
		cancelled <- gate.Wait(ctx)
	}()
	cancel()
	select {
	case err := <-cancelled:
		if err != context.Canceled {
			t.Fatalf("err = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancel did not unblock")
	}
}
