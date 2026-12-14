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

func TestValuesSnapshot(t *testing.T) {
	values := New[string, int]()
	values.Set("a", 1)
	values.Set("b", 2)
	got := values.Values()
	if len(got) != 2 {
		t.Fatalf("len = %d", len(got))
	}
	got[0] = 99
	values.Set("c", 3)
	if len(got) != 2 {
		t.Fatal("snapshot changed length")
	}
	again := map[int]int{}
	for _, value := range values.Values() {
		again[value]++
	}
	if again[1] != 1 || again[2] != 1 || again[3] != 1 || again[99] != 0 {
		t.Fatalf("map = %v", again)
	}
}

func TestValuesConcurrentWithSet(t *testing.T) {
	values := New[int, int]()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			values.Set(i, i)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			_ = values.Values()
		}
	}()
	wg.Wait()
}
