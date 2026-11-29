package background

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWaitWaitsForTheBackgroundWork(t *testing.T) {
	var finished atomic.Bool
	Go(func() {
		time.Sleep(50 * time.Millisecond)
		finished.Store(true)
	})

	require.NoError(t, Wait(t.Context()))
	assert.True(t, finished.Load())
}

func TestWaitGivesUpWhenTheContextEnds(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	Go(func() { <-release })

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, Wait(ctx), context.DeadlineExceeded)
}

func TestWaitWaitsForARequestInProgress(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	go Do(func() {
		close(started)
		<-release
	})
	<-started

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, Wait(ctx), context.DeadlineExceeded)

	close(release)
	require.NoError(t, Wait(t.Context()))
}
