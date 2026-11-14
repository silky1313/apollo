package cmap

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestGetOrCreateRunsOnce(t *testing.T) {
	streams := New[string, *int]()
	var creates atomic.Int32
	var wg sync.WaitGroup
	got := make([]*int, 8)
	wg.Add(len(got))
	for i := range got {
		go func() {
			defer wg.Done()
			value, _ := streams.GetOrCreate("sha", func() *int {
				creates.Add(1)
				time.Sleep(20 * time.Millisecond)
				n := 1
				return &n
			})
			got[i] = value
		}()
	}
	wg.Wait()
	if creates.Load() != 1 {
		t.Fatalf("creates = %d", creates.Load())
	}
	for i := 1; i < len(got); i++ {
		if got[i] != got[0] {
			t.Fatal("callers did not share the created value")
		}
	}
}
