package middleware

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func resetConcurrencyCounters() {
	concurrencyCounters.Range(func(key, _ any) bool {
		concurrencyCounters.Delete(key)
		return true
	})
}

func TestConcurrencyCounterRejectsAtLimitAndDeletesAtZero(t *testing.T) {
	resetConcurrencyCounters()
	t.Cleanup(resetConcurrencyCounters)

	first, ok := acquireConcurrency(1, 1)
	require.True(t, ok)
	_, ok = acquireConcurrency(1, 1)
	assert.False(t, ok)
	assert.Equal(t, int32(1), GetUserCurrentConcurrency(1))

	releaseConcurrency(1, first)
	assert.Equal(t, int32(0), GetUserCurrentConcurrency(1))
	_, exists := concurrencyCounters.Load(1)
	assert.False(t, exists)

	// A duplicate release must not create a negative count.
	releaseConcurrency(1, first)
	assert.Equal(t, int32(0), GetUserCurrentConcurrency(1))
}

func TestConcurrencyCounterAcquireReleaseRace(t *testing.T) {
	resetConcurrencyCounters()
	t.Cleanup(resetConcurrencyCounters)

	const (
		userID  = 2
		limit   = 4
		workers = 32
		rounds  = 200
	)
	var active atomic.Int32
	var exceeded atomic.Bool
	start := make(chan struct{})
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < rounds; i++ {
				counter, ok := acquireConcurrency(userID, limit)
				if !ok {
					continue
				}
				if active.Add(1) > limit {
					exceeded.Store(true)
				}
				active.Add(-1)
				releaseConcurrency(userID, counter)
			}
		}()
	}
	close(start)
	wg.Wait()

	assert.False(t, exceeded.Load())
	assert.Equal(t, int32(0), active.Load())
	assert.Equal(t, int32(0), GetUserCurrentConcurrency(userID))
	_, exists := concurrencyCounters.Load(userID)
	assert.False(t, exists)
}
