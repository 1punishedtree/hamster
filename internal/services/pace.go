package services

import (
	"context"
	"sync"

	"github.com/15b883/hamster/internal/dsm"
)

// transferGate is the pause/resume switch for the one upload or download in flight.
type transferGate struct {
	mu        sync.Mutex
	paused    bool
	pauseWait chan struct{}
	resume    chan struct{}
}

func newTransferGate() *transferGate {
	return &transferGate{
		pauseWait: make(chan struct{}),
		resume:    make(chan struct{}),
	}
}

func (g *transferGate) Paused() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.paused
}

// PauseSignal is closed when the next pause begins. It is already closed when
// the transfer is paused now.
func (g *transferGate) PauseSignal() <-chan struct{} {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.paused {
		ch := make(chan struct{})
		close(ch)
		return ch
	}
	return g.pauseWait
}

func (g *transferGate) Pause() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.paused {
		return
	}
	g.paused = true
	close(g.pauseWait)
}

func (g *transferGate) Resume() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.paused {
		return
	}
	g.paused = false
	close(g.resume)
	g.resume = make(chan struct{})
	g.pauseWait = make(chan struct{})
}

// Wait blocks while the transfer is paused. It returns ctx.Err() when the
// caller cancels, including while paused.
func (g *transferGate) Wait(ctx context.Context) error {
	for {
		g.mu.Lock()
		paused := g.paused
		resume := g.resume
		g.mu.Unlock()
		if !paused {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-resume:
		}
	}
}

var _ dsm.Pacer = (*transferGate)(nil)

type xferSlot struct {
	mu   sync.Mutex
	gate *transferGate
	last Transfer
	seq  uint64
}

func (f *Files) startGate() *transferGate {
	gate := newTransferGate()
	f.xfer.mu.Lock()
	f.xfer.gate = gate
	f.xfer.mu.Unlock()
	return gate
}

func (f *Files) stopGate() {
	f.xfer.mu.Lock()
	f.xfer.gate = nil
	f.xfer.mu.Unlock()
}

func (f *Files) emitTransfer(event Transfer) {
	f.xfer.mu.Lock()
	if f.xfer.gate != nil {
		event.Paused = f.xfer.gate.Paused()
	}
	f.xfer.seq++
	event.Seq = f.xfer.seq
	f.xfer.last = event
	snapshot := event
	f.xfer.mu.Unlock()
	emit(snapshot)
}

// PauseTransfer pauses the upload or download that is running now.
func (f *Files) PauseTransfer() { f.setPaused(true) }

// ResumeTransfer continues the upload or download paused by PauseTransfer.
func (f *Files) ResumeTransfer() { f.setPaused(false) }

func (f *Files) setPaused(pause bool) {
	f.xfer.mu.Lock()
	gate := f.xfer.gate
	active := gate != nil && f.xfer.last.Active
	f.xfer.mu.Unlock()
	if !active {
		return
	}
	if pause {
		gate.Pause()
	} else {
		gate.Resume()
	}
	f.xfer.mu.Lock()
	if f.xfer.gate != gate || !f.xfer.last.Active {
		f.xfer.mu.Unlock()
		return
	}
	f.xfer.last.Paused = gate.Paused()
	f.xfer.seq++
	f.xfer.last.Seq = f.xfer.seq
	snapshot := f.xfer.last
	f.xfer.mu.Unlock()
	emit(snapshot)
}
